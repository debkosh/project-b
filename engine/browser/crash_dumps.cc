#include "project_b/engine/browser/crash_dumps.h"

#include <signal.h>
#include <string.h>

#include <algorithm>
#include <cstdint>
#include <map>
#include <memory>
#include <optional>
#include <string>
#include <vector>

#include "base/compiler_specific.h"
#include "base/containers/span.h"
#include "base/files/file_path.h"
#include "base/numerics/byte_conversions.h"
#include "base/strings/string_number_conversions.h"
#include "base/strings/stringprintf.h"
#include "build/build_config.h"
#include <time.h>
#include "components/crash/core/app/crashpad.h"
#include "third_party/crashpad/crashpad/client/annotation.h"
#include "third_party/crashpad/crashpad/client/crash_report_database.h"
#include "third_party/crashpad/crashpad/snapshot/cpu_context.h"
#include "third_party/crashpad/crashpad/snapshot/exception_snapshot.h"
#include "third_party/crashpad/crashpad/snapshot/memory_snapshot.h"
#include "third_party/crashpad/crashpad/snapshot/minidump/process_snapshot_minidump.h"
#include "third_party/crashpad/crashpad/snapshot/module_snapshot.h"
#include "third_party/crashpad/crashpad/snapshot/thread_snapshot.h"
#include "third_party/crashpad/crashpad/util/file/file_reader.h"

namespace project_b {

namespace {

// The most frames a thread's walk gives.
constexpr int kMostFrames = 64;

// A thread's stack, read whole from the dump, to walk.
class Stack : public crashpad::MemorySnapshot::Delegate {
 public:
  explicit Stack(const crashpad::MemorySnapshot* m) : base_(m ? m->Address() : 0) {
    if (m) {
      m->Read(this);
    }
  }

  bool MemorySnapshotDelegateRead(void* data, size_t size) override {
    // crashpad's interface hands the stack as a pointer and a size.
    base::span<const uint8_t> read =
        UNSAFE_BUFFERS(base::span(static_cast<const uint8_t*>(data), size));
    bytes_.assign(read.begin(), read.end());
    return true;
  }

  // The 8 bytes at address, if the stack holds them.
  std::optional<uint64_t> At(uint64_t address) const {
    if (address < base_ || address + 8 > base_ + bytes_.size()) {
      return std::nullopt;
    }
    return base::U64FromNativeEndian(
        base::span(bytes_).subspan(static_cast<size_t>(address - base_)).first<8u>());
  }

 private:
  uint64_t base_;
  std::vector<uint8_t> bytes_;
};

// The address a return address points to, without the bits arm64 signs it with.
uint64_t Strip(const crashpad::CPUContext& c, uint64_t address) {
  return c.architecture == crashpad::kCPUArchitectureARM64 ? address & ((1ULL << 48) - 1)
                                                           : address;
}

// The frames of a thread, by its frame pointers: the program counter, on arm64 the link
// register, then each saved return address up the chain of frame records.
std::vector<uint64_t> Walk(const crashpad::CPUContext& c, const Stack& stack) {
  std::vector<uint64_t> frames;
  uint64_t fp = 0;
  if (c.architecture == crashpad::kCPUArchitectureARM64) {
    frames.push_back(c.arm64->pc);
    frames.push_back(Strip(c, c.arm64->regs[30]));
    fp = c.arm64->regs[29];
  } else if (c.architecture == crashpad::kCPUArchitectureX86_64) {
    frames.push_back(c.x86_64->rip);
    fp = c.x86_64->rbp;
  } else {
    return frames;
  }
  while (fp && frames.size() < kMostFrames) {
    std::optional<uint64_t> next = stack.At(fp);
    std::optional<uint64_t> ret = stack.At(fp + 8);
    if (!next || !ret || !*ret) {
      break;
    }
    frames.push_back(Strip(c, *ret));
    if (*next <= fp) {
      break;
    }
    fp = *next;
  }
  return frames;
}

std::string Where(const std::vector<const crashpad::ModuleSnapshot*>& modules, uint64_t pc) {
  for (const crashpad::ModuleSnapshot* m : modules) {
    if (pc >= m->Address() && pc < m->Address() + m->Size()) {
      std::string name = base::FilePath(m->Name()).BaseName().AsUTF8Unsafe();
      std::vector<uint8_t> id = m->BuildID();
      return base::StringPrintf("%s+0x%llx", name.c_str(),
                                static_cast<unsigned long long>(pc - m->Address())) +
             (id.empty() ? "" : " (" + base::HexEncodeLower(id) + ")");
    }
  }
  return "?";
}

// What a dump says, as lines.
std::string Describe(const crashpad::CrashReportDatabase::Report& report) {
  char when[32] = "";
  struct tm utc;
  if (gmtime_r(&report.creation_time, &utc)) {
    strftime(when, sizeof(when), "%Y-%m-%d %H:%M:%S UTC", &utc);
  }
  std::string out = "Crash dump " + report.file_path.BaseName().AsUTF8Unsafe() + ", " + when + "\n";
  crashpad::FileReader reader;
  crashpad::ProcessSnapshotMinidump dump;
  if (!reader.Open(report.file_path) || !dump.Initialize(&reader)) {
    return out + "  (the dump doesn't read)\n";
  }
  // The crash keys: the process's, then every module's, LOG_FATAL first.
  std::map<std::string, std::string> keys = dump.AnnotationsSimpleMap();
  const std::vector<const crashpad::ModuleSnapshot*> modules = dump.Modules();
  for (const crashpad::ModuleSnapshot* m : modules) {
    for (const auto& [k, v] : m->AnnotationsSimpleMap()) {
      keys[k] = v;
    }
    for (const crashpad::AnnotationSnapshot& a : m->AnnotationObjects()) {
      if (a.type == static_cast<uint16_t>(crashpad::Annotation::Type::kString)) {
        keys[a.name] = std::string(a.value.begin(), a.value.end());
      }
    }
  }
  if (auto it = keys.find("ptype"); it != keys.end()) {
    out += "  Process: " + it->second + "\n";
  }
  if (auto it = keys.find("LOG_FATAL"); it != keys.end()) {
    out += "  Message: " + it->second + "\n";
  }
  const crashpad::ExceptionSnapshot* exception = dump.Exception();
  if (!exception) {
    return out + "  (no exception in the dump)\n";
  }
  const uint32_t code = exception->Exception();
#if BUILDFLAG(IS_POSIX) && !BUILDFLAG(IS_MAC)
  const char* name = code < NSIG ? strsignal(static_cast<int>(code)) : nullptr;
  out += base::StringPrintf("  Signal: %u%s%s, at 0x%llx\n", code, name ? " " : "", name ? name : "",
                            static_cast<unsigned long long>(exception->ExceptionAddress()));
#else
  out += base::StringPrintf("  Exception: %u, code %u, at 0x%llx\n", code,
                            exception->ExceptionInfo(),
                            static_cast<unsigned long long>(exception->ExceptionAddress()));
#endif
  const crashpad::ThreadSnapshot* thread = nullptr;
  for (const crashpad::ThreadSnapshot* t : dump.Threads()) {
    if (t->ThreadID() == exception->ThreadID()) {
      thread = t;
    }
  }
  if (const crashpad::CPUContext* context = exception->Context()) {
    Stack stack(thread ? thread->Stack() : nullptr);
    out += "  Frames of the thread that crashed" +
           (thread && !thread->ThreadName().empty() ? " (" + thread->ThreadName() + ")" : "") +
           ":\n";
    int i = 0;
    for (uint64_t pc : Walk(*context, stack)) {
      out += base::StringPrintf("    #%02d 0x%016llx %s\n", i++, static_cast<unsigned long long>(pc),
                                Where(modules, pc).c_str());
    }
  }
  for (const auto& [k, v] : keys) {
    if (k != "LOG_FATAL" && k != "ptype" && !v.empty()) {
      out += "  " + k + ": " + v + "\n";
    }
  }
  return out;
}

}  // namespace

std::string CrashDumpsText(int newest) {
  // Reading the dumps is file work, small, asked for only when the person opens or saves a
  // report.
  std::optional<base::FilePath> path = crash_reporter::GetCrashpadDatabasePath();
  if (!path) {
    return "(crashpad isn't running)";
  }
  std::unique_ptr<crashpad::CrashReportDatabase> database =
      crashpad::CrashReportDatabase::InitializeWithoutCreating(*path);
  if (!database) {
    return std::string();
  }
  std::vector<crashpad::CrashReportDatabase::Report> reports, pending;
  database->GetCompletedReports(&reports);
  database->GetPendingReports(&pending);
  reports.insert(reports.end(), pending.begin(), pending.end());
  std::sort(reports.begin(), reports.end(),
            [](const auto& a, const auto& b) { return a.creation_time > b.creation_time; });
  std::string out;
  for (int i = 0; i < newest && i < static_cast<int>(reports.size()); i++) {
    out += (i ? "\n" : "") + Describe(reports[i]);
  }
  return out;
}

}  // namespace project_b
