#include "project_b/engine/common/crash_reporter.h"

#include <string>

#include "base/compiler_specific.h"
#include "base/containers/span.h"
#include "base/files/file_path.h"
#include "base/no_destructor.h"
#include "base/path_service.h"
#include "build/build_config.h"
#include "components/crash/core/app/crash_reporter_client.h"
#include "components/crash/core/app/crashpad.h"

#if BUILDFLAG(IS_LINUX) || BUILDFLAG(IS_ANDROID)
#include <link.h>
#include <signal.h>
#include <ucontext.h>

#include <array>
#include <string_view>

#include "v8/include/v8-wasm-trap-handler-posix.h"
#endif

#if BUILDFLAG(IS_ANDROID)
#include "base/android/path_utils.h"
#include "third_party/crashpad/crashpad/client/crashpad_client.h"
#endif

namespace project_b {

namespace {

base::FilePath& DumpsDir() {
  static base::NoDestructor<base::FilePath> dir;
  return *dir;
}

class Client : public crash_reporter::CrashReporterClient {
 public:
#if BUILDFLAG(IS_POSIX) && !BUILDFLAG(IS_MAC)
  base::FilePath GetReporterLogFilename() override {
    return base::FilePath(FILE_PATH_LITERAL("uploads.log"));
  }
#endif

  bool GetCrashDumpLocation(base::FilePath* crash_dir) override {
    base::FilePath dir = DumpsDir();
#if BUILDFLAG(IS_ANDROID)
    if (dir.empty() && base::android::GetDataDirectory(&dir)) {
      dir = dir.Append(FILE_PATH_LITERAL("crashes"));
    }
#endif
    if (dir.empty()) {
      return false;
    }
    *crash_dir = dir;
    return true;
  }

  void GetProductInfo(crash_reporter::ProductInfo* product_info) override {
    *product_info = crash_reporter::ProductInfo("Project B", "", "");
  }

  // Nothing leaves the device: no consent to upload, and nowhere to upload to.
  bool GetCollectStatsConsent() override { return false; }
  std::string GetUploadUrl() override { return std::string(); }

  bool EnableBreakpadForProcess(const std::string& process_type) override {
    return true;
  }
};

Client& TheClient() {
  static base::NoDestructor<Client> client;
  return *client;
}

#if BUILDFLAG(IS_LINUX) || BUILDFLAG(IS_ANDROID)
// The Go core's own code, libcore.so's executable segments, and its handlers of the signals
// crashpad takes, as Go installed them when the library loaded, before crashpad. Kept before
// crashpad starts, so the handler below reads them without a lock or a call that isn't safe
// in a signal handler.
constexpr int kGoSignals[] = {SIGSEGV, SIGBUS, SIGFPE, SIGILL, SIGTRAP};
uintptr_t go_text_start = 0;
uintptr_t go_text_end = 0;
std::array<struct sigaction, NSIG> go_actions;

int FindGo(struct dl_phdr_info* info, size_t, void*) {
  if (!info->dlpi_name || !std::string_view(info->dlpi_name).ends_with("/libcore.so")) {
    return 0;
  }
  // The loader hands the program headers as a pointer and a count.
  const base::span<const ElfW(Phdr)> headers =
      UNSAFE_BUFFERS(base::span(info->dlpi_phdr, static_cast<size_t>(info->dlpi_phnum)));
  for (const ElfW(Phdr)& p : headers) {
    if (p.p_type == PT_LOAD && (p.p_flags & PF_X)) {
      const uintptr_t start = info->dlpi_addr + p.p_vaddr;
      if (!go_text_start || start < go_text_start) {
        go_text_start = start;
      }
      if (start + p.p_memsz > go_text_end) {
        go_text_end = start + p.p_memsz;
      }
    }
  }
  return 1;
}

uintptr_t PCOf(void* context) {
  const ucontext_t* uc = static_cast<const ucontext_t*>(context);
#if defined(ARCH_CPU_ARM64)
  return uc->uc_mcontext.pc;
#elif defined(ARCH_CPU_X86_64)
  return uc->uc_mcontext.gregs[REG_RIP];
#else
  return 0;
#endif
}

// What crashpad asks first, on any crash signal: V8 takes a WebAssembly trap, and Go a fault
// in its own code, which it may recover from as a panic; crashpad then does nothing. Anything
// else is crashpad's, and leaves a dump.
bool FirstChance(int signo, siginfo_t* info, void* context) {
  if (v8::TryHandleWebAssemblyTrapPosix(signo, info, context)) {
    return true;
  }
  const uintptr_t pc = PCOf(context);
  if (go_text_start && pc >= go_text_start && pc < go_text_end && signo > 0 && signo < NSIG) {
    const struct sigaction& go = go_actions[static_cast<size_t>(signo)];
    if (go.sa_flags & SA_SIGINFO) {
      if (go.sa_sigaction) {
        go.sa_sigaction(signo, info, context);
        return true;
      }
    } else if (go.sa_handler != SIG_DFL && go.sa_handler != SIG_IGN && go.sa_handler) {
      go.sa_handler(signo);
      return true;
    }
  }
  return false;
}

#if BUILDFLAG(IS_ANDROID)
// Android's crash component has no first-chance hook of its own, so crashpad's client takes
// FirstChance directly, as the component does on Linux.
bool FirstChanceOnAndroid(int signo, siginfo_t* info, ucontext_t* context) {
  return FirstChance(signo, info, context);
}
#endif

void KeepGo() {
  dl_iterate_phdr(&FindGo, nullptr);
  for (int signo : kGoSignals) {
    sigaction(signo, nullptr, &go_actions[static_cast<size_t>(signo)]);
  }
}
#endif

}  // namespace

void SetCrashDumpsDir(const base::FilePath& dir) {
  DumpsDir() = dir;
}

void StartCrashReporter(const std::string& process_type) {
  crash_reporter::SetCrashReporterClient(&TheClient());
#if BUILDFLAG(IS_LINUX) || BUILDFLAG(IS_ANDROID)
  if (process_type.empty()) {
    KeepGo();
  }
#endif
  crash_reporter::InitializeCrashpad(process_type.empty(), process_type);
#if BUILDFLAG(IS_ANDROID)
  // Only the browser process runs crashpad's signal handler, the one the hook joins: a child
  // runs a sandboxed handler of its own, where the hook found no handler and every child
  // crashed at start. Go lives in the browser process only, so the hook is needed only there.
  if (process_type.empty()) {
    crashpad::CrashpadClient::SetFirstChanceExceptionHandler(&FirstChanceOnAndroid);
  }
#elif BUILDFLAG(IS_LINUX)
  crash_reporter::SetFirstChanceExceptionHandler(&FirstChance);
#endif
}

}  // namespace project_b
