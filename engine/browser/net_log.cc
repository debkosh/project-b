#include "project_b/engine/browser/net_log.h"

#include <utility>

#include "base/command_line.h"
#include "base/files/file.h"
#include "base/files/file_path.h"
#include "base/files/file_util.h"
#include "base/functional/bind.h"
#include "base/logging.h"
#include "base/memory/raw_ptr.h"
#include "base/no_destructor.h"
#include "base/task/sequenced_task_runner.h"
#include "base/task/thread_pool.h"
#include "base/time/time.h"
#include "base/timer/timer.h"
#include "base/values.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/storage_partition.h"
#include "mojo/public/cpp/bindings/remote.h"
#include "net/base/net_errors.h"
#include "net/log/net_log_capture_mode.h"
#include "net/log/file_net_log_observer.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/hooks.h"
#include "services/network/public/mojom/net_log.mojom.h"
#include "services/network/public/mojom/network_context.mojom.h"

namespace project_b {

namespace {

// The net log is unbounded within a file, and goes on in the other file, emptied, once its
// own has passed this: the two keep 20 MB, give or take what it writes between looks. A
// bounded exporter would keep the bound itself, but it first makes a scratch folder in the
// temp folder, and the Mac's network sandbox writes only under the copy's folder, so there
// it failed with ERR_INSUFFICIENT_RESOURCES on every start.
constexpr int64_t kFileBytes = 10 * 1024 * 1024;

// How often the running file's size is looked at.
constexpr base::TimeDelta kLookEvery = base::Seconds(10);

// How long after the network service went away the net log starts again in the one that
// replaces it.
constexpr base::TimeDelta kRestartAfter = base::Seconds(1);

struct NetLog {
  raw_ptr<content::BrowserContext> context = nullptr;
  mojo::Remote<network::mojom::NetLogExporter> exporter;
  // Which of the two files the running log writes, 0 or 1.
  int file = 0;
  // running: the exporter said its log started. stopping: Stop was asked and hasn't
  // answered.
  bool running = false;
  bool stopping = false;
  // tell: FinishNetLog is waiting for the file being closed.
  bool tell = false;
  base::RepeatingTimer look;
};

NetLog& State() {
  static base::NoDestructor<NetLog> state;
  return *state;
}

base::FilePath PathOf(int file) {
  return State().context->GetPath().AppendASCII(file ? "netlog-1.json" : "netlog-0.json");
}

void Finished(const base::FilePath& path) {
  hooks::Args args;
  args.Str(path.AsUTF8Unsafe());
  hooks::Fire(PB_EVENT_NET_LOG_FINISHED, args);
}

void Begin();

// The network service went away, as it does when it crashes: the log it was writing is
// lost, and the next starts in the one content makes in its place.
void Lost() {
  NetLog& s = State();
  s.running = s.stopping = false;
  s.exporter.reset();
  if (s.tell) {
    // The file being closed is lost with it.
    s.tell = false;
    Finished(base::FilePath());
  }
  base::SequencedTaskRunner::GetCurrentDefault()->PostDelayedTask(FROM_HERE, base::BindOnce(&Begin),
                                                                  kRestartAfter);
}

// Begin starts a log in the file whose turn it is, opened off the main thread.
void Begin() {
  NetLog& s = State();
  s.exporter.reset();
  if (!s.context) {
    // Stopped for good.
    return;
  }
  s.context->GetDefaultStoragePartition()->GetNetworkContext()->CreateNetLogExporter(
      s.exporter.BindNewPipeAndPassReceiver());
  s.exporter.set_disconnect_handler(base::BindOnce(&Lost));
  base::ThreadPool::PostTaskAndReplyWithResult(
      FROM_HERE, {base::MayBlock(), base::TaskShutdownBehavior::SKIP_ON_SHUTDOWN},
      base::BindOnce(
          [](base::FilePath path) {
            return base::File(path, base::File::FLAG_CREATE_ALWAYS | base::File::FLAG_WRITE);
          },
          PathOf(s.file)),
      base::BindOnce([](base::File file) {
        NetLog& s = State();
        if (!file.IsValid() || !s.exporter) {
          LOG(WARNING) << "net log: can't open its file: "
                       << base::File::ErrorToString(file.error_details());
          return;
        }
        s.exporter->Start(std::move(file), base::DictValue(), net::NetLogCaptureMode::kDefault,
                          net::NetLogFileFormat::kJson,
                          network::mojom::NetLogExporter::kUnlimitedFileSize,
                          base::BindOnce([](int32_t error) {
                            State().running = error == net::OK;
                            if (error != net::OK) {
                              LOG(WARNING) << "net log: " << net::ErrorToShortString(error);
                            }
                          }));
      }));
}

// Close closes the running log and starts the next in the other file; when it is closed,
// FinishNetLog is answered if it asked.
void Close() {
  NetLog& s = State();
  s.running = false;
  s.stopping = true;
  s.exporter->Stop(base::DictValue(), base::BindOnce([](int32_t error) {
                     NetLog& s = State();
                     s.stopping = false;
                     const base::FilePath done = PathOf(s.file);
                     s.file = 1 - s.file;
                     Begin();
                     if (s.tell) {
                       s.tell = false;
                       Finished(error == net::OK ? done : base::FilePath());
                     }
                   }));
}

// Look goes on in the other file once the running one has passed kFileBytes.
void Look() {
  NetLog& s = State();
  if (!s.running || s.stopping) {
    return;
  }
  const int file = s.file;
  base::ThreadPool::PostTaskAndReplyWithResult(
      FROM_HERE, {base::MayBlock(), base::TaskShutdownBehavior::SKIP_ON_SHUTDOWN},
      base::BindOnce([](base::FilePath path) { return base::GetFileSize(path).value_or(0); },
                     PathOf(file)),
      base::BindOnce(
          [](int file, int64_t bytes) {
            NetLog& s = State();
            if (s.running && !s.stopping && s.file == file && bytes >= kFileBytes) {
              Close();
            }
          },
          file));
}

}  // namespace

void StartNetLog(content::BrowserContext* context) {
  if (base::CommandLine::ForCurrentProcess()->HasSwitch("pb-no-net-log")) {
    return;
  }
  NetLog& s = State();
  s.context = context;
  s.look.Start(FROM_HERE, kLookEvery, base::BindRepeating(&Look));
  Begin();
}

void FinishNetLog() {
  NetLog& s = State();
  if (s.stopping) {
    // The one stopping now is told when it is closed, and that answers this too.
    s.tell = true;
    return;
  }
  if (!s.running) {
    Finished(base::FilePath());
    return;
  }
  s.tell = true;
  Close();
}

void StopNetLog() {
  NetLog& s = State();
  s.look.Stop();
  s.exporter.reset();
  s.running = s.stopping = s.tell = false;
  s.context = nullptr;
}

}  // namespace project_b
