#include "project_b/engine/common/renderer_client.h"

#include <array>
#include <vector>

#include "base/command_line.h"
#include "base/containers/flat_map.h"
#include "base/containers/flat_set.h"
#include "base/functional/bind.h"
#include "base/json/json_reader.h"
#include "base/json/string_escape.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/weak_ptr.h"
#include "base/no_destructor.h"
#include "base/strings/string_number_conversions.h"
#include "base/strings/string_util.h"
#include "base/values.h"
#include "build/build_config.h"
#include "components/js_injection/renderer/js_communication.h"
#include "components/spellcheck/spellcheck_buildflags.h"
#include "content/public/renderer/render_frame.h"
#include "content/public/renderer/render_frame_observer.h"
#include "content/public/renderer/render_thread.h"
#include "content/public/renderer/render_thread_observer.h"
#include "base/task/single_thread_task_runner.h"
#include "ipc/ipc_channel_proxy.h"
#include "mojo/public/cpp/bindings/associated_receiver.h"
#include "mojo/public/cpp/bindings/associated_remote.h"
#include "mojo/public/cpp/bindings/associated_receiver_set.h"
#include "project_b/engine/common/blocker_client.h"
#include "project_b/engine/common/worlds.h"
#include "project_b/engine/mojom/project_b.mojom.h"
#include "third_party/blink/public/common/associated_interfaces/associated_interface_provider.h"
#include "third_party/blink/public/common/associated_interfaces/associated_interface_registry.h"
#include "third_party/blink/public/platform/web_isolated_world_info.h"
#include "third_party/blink/public/platform/web_runtime_features.h"
#include "third_party/blink/public/platform/web_security_origin.h"
#include "third_party/blink/public/platform/web_string.h"
#include "third_party/blink/public/web/web_css_origin.h"
#include "third_party/blink/public/web/web_document.h"
#include "third_party/blink/public/web/web_local_frame.h"
#include "third_party/blink/public/web/web_script_source.h"
#include "v8/include/v8-context.h"
#include "v8/include/v8-function.h"
#include "v8/include/v8-function-callback.h"
#include "v8/include/v8-isolate.h"
#include "v8/include/v8-local-handle.h"
#include "v8/include/v8-object.h"
#include "v8/include/v8-primitive.h"
#include "net/base/net_errors.h"
#include "net/url_request/redirect_info.h"
#include "project_b/engine/common/block_rules.h"
#include "project_b/engine/common/print_helper.h"

#if BUILDFLAG(USE_BROWSER_SPELLCHECKER)
#include "components/spellcheck/renderer/spellcheck.h"
#include "components/spellcheck/renderer/spellcheck_provider.h"
#include "services/service_manager/public/cpp/local_interface_provider.h"
#include "third_party/blink/public/web/web_element.h"
#include "third_party/blink/public/web/web_form_control_element.h"
#endif
#include "services/network/public/cpp/resource_request.h"
#include "third_party/blink/public/common/loader/url_loader_throttle.h"
#include "third_party/blink/public/platform/url_loader_throttle_provider.h"

namespace project_b {

namespace {

// Tells the browser of each request the ad blocker refused, by its frame, so the frame's tab
// counts it. Throttles run on more than one thread; the browser is told from the main one.
class Reporter {
 public:
  static Reporter& Get() {
    static base::NoDestructor<Reporter> reporter;
    return *reporter;
  }

  // On the main thread, as the renderer starts.
  void Start() {
    main_ = base::SingleThreadTaskRunner::GetCurrentDefault();
    content::RenderThread::Get()->GetChannel()->GetRemoteAssociatedInterface(&remote_);
  }

  // Any thread.
  void Blocked(const blink::LocalFrameToken& frame) {
    if (!main_) {
      return;
    }
    main_->PostTask(FROM_HERE, base::BindOnce(
                                   [](base::UnguessableToken frame) {
                                     Reporter& r = Get();
                                     if (r.remote_) {
                                       r.remote_->Blocked(frame);
                                     }
                                   },
                                   frame.value()));
  }

 private:
  scoped_refptr<base::SingleThreadTaskRunner> main_;
  mojo::AssociatedRemote<mojom::AdReports> remote_;
};

// Fails a request to a blocked host as it starts or as it is redirected there, as the
// administrator's, first; and one the blocker refuses, as the client's, which the browser
// counts for the tab. The blocker is asked in the browser (blocker_client.h): the request
// waits for its answer, unless the same question was answered lately.
class BlockThrottle : public blink::URLLoaderThrottle {
 public:
  explicit BlockThrottle(std::optional<blink::LocalFrameToken> frame)
      : frame_(frame) {}

  // A synchronous load, as a synchronous XMLHttpRequest or a worker's importScripts, runs
  // its throttles on another thread. This one keeps nothing tied to a thread (Reporter
  // posts to the main one, the blocker's pipe is usable from any, its answer comes back to
  // the thread that asked, and the weak pointers are first made there), so it may go; the
  // default refuses, which kills the page.
  void DetachFromCurrentSequence() override {}

  void WillStartRequest(network::ResourceRequest* request,
                        bool* defer) override {
    if (block_rules::Blocks(request->url)) {
      delegate_->CancelWithError(net::ERR_BLOCKED_BY_ADMINISTRATOR);
      return;
    }
    question_ = blocker_client::QuestionFor(*request);
    Ask(defer);
  }

  void WillRedirectRequest(
      net::RedirectInfo* redirect_info,
      const network::mojom::URLResponseHead& response_head,
      bool* defer,
      network::HttpRequestHeadersUpdateParams* headers_update_params) override {
    if (block_rules::Blocks(redirect_info->new_url)) {
      delegate_->CancelWithError(net::ERR_BLOCKED_BY_ADMINISTRATOR);
      return;
    }
    if (question_) {
      question_ = blocker_client::RedirectedTo(*question_, redirect_info->new_url);
    }
    redirected_ = true;
    Ask(defer);
  }

 private:
  // Asks the blocker of the request where it goes now: an answer kept is used at once,
  // else the request waits for the browser's.
  void Ask(bool* defer) {
    if (!question_ || !blocker_client::Asks(*question_)) {
      return;
    }
    if (std::optional<int32_t> verdict = blocker_client::Remembered(*question_)) {
      if (*verdict != mojom::kBlockerAllow) {
        Refuse();
      }
      return;
    }
    *defer = true;
    blocker_client::Ask(*question_, base::BindOnce(&BlockThrottle::Answered,
                                                   weak_factory_.GetWeakPtr()));
  }

  // A redirect goes on, counted as a block is: the browser kept the stand-in the blocker
  // gave, and serves it in front of the network as the request reaches it, so the request
  // never goes out (engine/browser/blocker.cc, StandInFactory). Only as the request
  // starts, though: the network follows a redirect of a request itself, past the browser,
  // so a redirect answered then is a block.
  void Answered(int32_t verdict) {
    if (verdict == mojom::kBlockerAllow) {
      delegate_->Resume();
    } else if (verdict == mojom::kBlockerRedirect && !redirected_) {
      Count();
      delegate_->Resume();
    } else {
      Refuse();
    }
  }

  void Count() {
    if (frame_) {
      Reporter::Get().Blocked(*frame_);
    }
  }

  void Refuse() {
    Count();
    delegate_->CancelWithError(net::ERR_BLOCKED_BY_CLIENT);
  }

  // The frame whose request it is; none for a worker's.
  std::optional<blink::LocalFrameToken> frame_;
  // What the blocker is asked of the request, and of each of its redirects; none when the
  // request isn't asked about.
  std::optional<blocker_client::Question> question_;
  // Whether the request was redirected.
  bool redirected_ = false;
  base::WeakPtrFactory<BlockThrottle> weak_factory_{this};
};

class BlockThrottleProvider : public blink::URLLoaderThrottleProvider {
 public:
  std::unique_ptr<blink::URLLoaderThrottleProvider> Clone() override {
    return std::make_unique<BlockThrottleProvider>();
  }

  std::vector<std::unique_ptr<blink::URLLoaderThrottle>> CreateThrottles(
      base::optional_ref<const blink::LocalFrameToken> local_frame_token,
      const network::ResourceRequest& request) override {
    std::vector<std::unique_ptr<blink::URLLoaderThrottle>> throttles;
    throttles.push_back(std::make_unique<BlockThrottle>(
        local_frame_token.has_value()
            ? std::optional<blink::LocalFrameToken>(*local_frame_token)
            : std::nullopt));
    return throttles;
  }

  void SetOnline(bool is_online) override {}
};

// The page scripts' worlds, by Go's number for each, in PBPageWorld's order (pb_abi.h):
// the isolated world each runs in, and the names its bridge has there. The form script's
// (docs/password-autofill.md) keeps the names its script and its tests know.
struct PageWorld {
  int isolated_world;
  const char* send;
  const char* receive;
  const char* transport;
};
constexpr std::array<PageWorld, 2> kPageWorlds = {{
    {kFormsWorld, "__pbFormsSend", "__pbFormsReceive", "__pbFormsTransport"},
    {kTranslateWorld, "__pbTranslateSend", "__pbTranslateReceive",
     "__pbTranslateTransport"},
}};
constexpr int32_t kPageWorldCount = static_cast<int32_t>(kPageWorlds.size());

bool IsPageWorld(int32_t world) {
  return world >= 0 && world < kPageWorldCount;
}

// The page script Go gave for each world, for every frame of this renderer.
std::string& PageScript(int32_t world) {
  static base::NoDestructor<std::array<std::string, kPageWorldCount>> scripts;
  return (*scripts)[world];
}

// What a page script's world has before the script runs: its transport, made over the
// one function the engine binds there, which it takes for itself so nothing else in that
// world can call it; and the way Go's messages are handed in. $1 is the send function's
// name, $2 the receiver's, $3 the transport's.
constexpr char kPageBridge[] = R"((() => {
  const send = globalThis.$1;
  delete globalThis.$1;
  let handler = null;
  globalThis.$2 = (kind, json) => handler && handler(kind, JSON.parse(json));
  globalThis.$3 = {
    send: (kind, payload) => send(kind, JSON.stringify(payload)),
    receive: (h) => { handler = h; },
  };
})();
)";

std::string PageBridge(const PageWorld& world) {
  return base::ReplaceStringPlaceholders(
      kPageBridge, std::vector<std::string>{world.send, world.receive, world.transport},
      nullptr);
}

// Takes what the browser says of the blocker, and the page scripts.
class Rules : public content::RenderThreadObserver,
              public mojom::Renderer {
 public:
  void RegisterMojoInterfaces(
      blink::AssociatedInterfaceRegistry* registry) override {
    registry->AddInterface<mojom::Renderer>(
        base::BindRepeating(&Rules::Bind, base::Unretained(this)));
  }
  void UnregisterMojoInterfaces(
      blink::AssociatedInterfaceRegistry* registry) override {
    registry->RemoveInterface(mojom::Renderer::Name_);
  }

  void SetBlocker(bool on, const std::string& watcher_script) override {
    blocker_client::Set(on, watcher_script);
  }
  void BlockerChanged() override { blocker_client::Changed(); }
  void SetBlockingOff(const std::vector<std::string>& origins) override {
    blocker_client::SetOff(origins);
  }

  void SetPageScript(int32_t world, const std::string& source) override {
    if (IsPageWorld(world)) {
      PageScript(world) = source;
    }
  }

 private:
  void Bind(mojo::PendingAssociatedReceiver<mojom::Renderer> receiver) {
    receivers_.Add(this, std::move(receiver));
  }

  mojo::AssociatedReceiverSet<mojom::Renderer> receivers_;
};

// Hands a frame's page script of world a message of the browser's (PageScripts, below).
void ToPageScript(content::RenderFrame* frame,
                  int32_t world,
                  const std::string& kind,
                  const std::string& json);

// Runs a frame's sparks in its page, in the page's own world, as other userscript managers
// run a script that asks for no extension APIs, so a spark can change what the page itself
// does: those at document start, the rest once its document has loaded, at the moments content runs scripts of the embedder's (RunScriptsAtDocument*
// below), as Blink forbids script in its own callbacks. The browser tells the frame before
// the page commits; told late, a spark whose moment has passed runs at once.
class Sparks : public content::RenderFrameObserver, public mojom::Frame {
 public:
  explicit Sparks(content::RenderFrame* frame)
      : content::RenderFrameObserver(frame), frame_(frame) {
    frame->GetAssociatedInterfaceRegistry()->AddInterface<mojom::Frame>(
        base::BindRepeating(&Sparks::Bind, base::Unretained(this)));
    Frames()[frame] = this;
  }
  ~Sparks() override { Frames().erase(frame_); }

  static Sparks* Of(content::RenderFrame* frame) {
    auto it = Frames().find(frame);
    return it == Frames().end() ? nullptr : it->second;
  }

  void SetSparks(const std::string& url,
                 std::vector<mojom::SparkPtr> sparks) override {
    url_ = url;
    sparks_ = std::move(sparks);
    RunDue();
  }

  // For the frame's page scripts, which have it from here: this is the frame's one
  // receiver.
  void PageMessage(int32_t world,
                   const std::string& kind,
                   const std::string& json) override {
    ToPageScript(frame_, world, kind, json);
  }

  void DidCommitProvisionalLoad(ui::PageTransition transition) override {
    started_ = loaded_ = false;
  }
  void AtDocumentStart() {
    started_ = true;
    RunDue();
  }
  void AtDocumentEnd() {
    loaded_ = true;
    RunDue();
  }
  void OnDestruct() override { delete this; }

 private:
  static base::flat_map<content::RenderFrame*, Sparks*>& Frames() {
    static base::NoDestructor<base::flat_map<content::RenderFrame*, Sparks*>> frames;
    return *frames;
  }

  void Bind(mojo::PendingAssociatedReceiver<mojom::Frame> receiver) {
    receiver_.reset();
    receiver_.Bind(std::move(receiver));
  }

  // Runs each spark for this page whose moment has come, once.
  void RunDue() {
    blink::WebLocalFrame* frame = render_frame()->GetWebFrame();
    if (!started_ || sparks_.empty() ||
        GURL(frame->GetDocument().Url()).spec() != url_) {
      return;
    }
    std::vector<mojom::SparkPtr> later;
    for (mojom::SparkPtr& spark : sparks_) {
      if (!spark->at_start && !loaded_) {
        later.push_back(std::move(spark));
        continue;
      }
      // Each in a function of its own, as other managers wrap them, so no two sparks, nor a
      // spark and the page, clash over a name declared at the top.
      const std::string code = "(function () {\n" + spark->source + "\n}).call(window);";
      frame->ExecuteScript(blink::WebScriptSource(blink::WebString::FromUtf8(code)));
    }
    sparks_ = std::move(later);
  }

  // Its frame, the key it is found by, which outlives its observers' notice.
  const raw_ptr<content::RenderFrame> frame_;
  std::string url_;
  std::vector<mojom::SparkPtr> sparks_;
  bool started_ = false;
  bool loaded_ = false;
  mojo::AssociatedReceiver<mojom::Frame> receiver_{this};
};

// Runs the page scripts in each frame's web page, at document start, each in a world of
// its own that the page's scripts can't reach, and carries their messages: a script's
// send is a function bound only in its world's context, which reaches the browser as the
// frame's own PageMessage with that world; and what the browser sends is handed to the
// script of the world it names.
class PageScripts : public content::RenderFrameObserver {
 public:
  explicit PageScripts(content::RenderFrame* frame)
      : content::RenderFrameObserver(frame), frame_(frame) {
    Frames()[frame] = this;
  }
  ~PageScripts() override { Frames().erase(frame_); }

  static PageScripts* Of(content::RenderFrame* frame) {
    auto it = Frames().find(frame);
    return it == Frames().end() ? nullptr : it->second;
  }

  // A world's context is made as its script first runs there: its send function goes in
  // then, and in no other world. The function carries Go's number for the world.
  void DidCreateScriptContext(v8::Local<v8::Context> context,
                              int32_t world_id) override {
    for (int32_t world = 0; world < kPageWorldCount; ++world) {
      if (world_id != kPageWorlds[world].isolated_world) {
        continue;
      }
      v8::Isolate* isolate = v8::Isolate::GetCurrent();
      v8::HandleScope handles(isolate);
      v8::Context::Scope scope(context);
      v8::Local<v8::Function> send;
      if (!v8::Function::New(context, &PageScripts::FromScript,
                             v8::Integer::New(isolate, world))
               .ToLocal(&send)) {
        return;
      }
      context->Global()
          ->Set(context,
                v8::String::NewFromUtf8(isolate, kPageWorlds[world].send)
                    .ToLocalChecked(),
                send)
          .Check();
      return;
    }
  }

  void DidCommitProvisionalLoad(ui::PageTransition transition) override {
    running_.fill(false);
  }

  // A web page's frame runs the scripts, in Go's order of the worlds, the form script
  // first; a page of ours, or one with no address of its own, runs nothing.
  void AtDocumentStart() {
    blink::WebLocalFrame* frame = render_frame()->GetWebFrame();
    if (!GURL(frame->GetDocument().Url()).SchemeIsHTTPOrHTTPS()) {
      return;
    }
    for (int32_t world = 0; world < kPageWorldCount; ++world) {
      if (running_[world] || PageScript(world).empty()) {
        continue;
      }
      running_[world] = true;
      frame->ExecuteScriptInIsolatedWorld(
          kPageWorlds[world].isolated_world,
          blink::WebScriptSource(blink::WebString::FromUtf8(
              PageBridge(kPageWorlds[world]) + PageScript(world))),
          blink::BackForwardCacheAware::kAllow);
    }
  }

  // The browser's message for world's script.
  void Receive(int32_t world, const std::string& kind, const std::string& json) {
    if (!IsPageWorld(world) || !running_[world]) {
      return;
    }
    const std::string receive = kPageWorlds[world].receive;
    const std::string code = "globalThis." + receive + " && globalThis." + receive +
                             "(" + base::GetQuotedJSONString(kind) + ", " +
                             base::GetQuotedJSONString(json) + ");";
    render_frame()->GetWebFrame()->ExecuteScriptInIsolatedWorld(
        kPageWorlds[world].isolated_world,
        blink::WebScriptSource(blink::WebString::FromUtf8(code)),
        blink::BackForwardCacheAware::kAllow);
  }

  void OnDestruct() override { delete this; }

 private:
  static base::flat_map<content::RenderFrame*, PageScripts*>& Frames() {
    static base::NoDestructor<base::flat_map<content::RenderFrame*, PageScripts*>>
        frames;
    return *frames;
  }

  // A script's send(kind, json), called in its own world: to the browser, as this frame's,
  // with the world the function was made for. The frame is the one whose context called,
  // found again each time.
  static void FromScript(const v8::FunctionCallbackInfo<v8::Value>& info) {
    v8::Local<v8::Data> data = info.DataV2();
    if (info.Length() != 2 || !info[0]->IsString() || !info[1]->IsString() ||
        !data->IsValue() || !data.As<v8::Value>()->IsInt32()) {
      return;
    }
    const int32_t world = data.As<v8::Value>().As<v8::Int32>()->Value();
    blink::WebLocalFrame* web = blink::WebLocalFrame::FrameForCurrentContext();
    content::RenderFrame* frame = web ? content::RenderFrame::FromWebFrame(web) : nullptr;
    PageScripts* scripts = frame ? Of(frame) : nullptr;
    if (!scripts || !IsPageWorld(world)) {
      return;
    }
    v8::String::Utf8Value kind(info.GetIsolate(), info[0]);
    v8::String::Utf8Value json(info.GetIsolate(), info[1]);
    if (!scripts->host_) {
      frame->GetRemoteAssociatedInterfaces()->GetInterface(&scripts->host_);
    }
    scripts->host_->PageMessage(world, std::string(*kind, kind.length()),
                                std::string(*json, json.length()));
  }

  // Its frame, the key it is found by, which outlives its observers' notice.
  const raw_ptr<content::RenderFrame> frame_;
  // Whether each world's script runs in the frame's document.
  std::array<bool, kPageWorldCount> running_ = {};
  mojo::AssociatedRemote<mojom::FrameHost> host_;
};

void ToPageScript(content::RenderFrame* frame,
                  int32_t world,
                  const std::string& kind,
                  const std::string& json) {
  if (PageScripts* scripts = PageScripts::Of(frame)) {
    scripts->Receive(world, kind, json);
  }
}

// What the watcher's world has before the watcher runs: __pbBlockerAsk(json, callback),
// its one way to ask the blocker, made over the function the engine binds there, which it
// takes for itself; and the way the answers are handed in.
constexpr char kBlockerBridge[] = R"((() => {
  const send = globalThis.__pbBlockerSend;
  delete globalThis.__pbBlockerSend;
  const waiting = new Map();
  let last = 0;
  globalThis.__pbBlockerAnswer = (id, json) => {
    const callback = waiting.get(id);
    waiting.delete(id);
    if (callback) callback(json);
  };
  globalThis.__pbBlockerAsk = (json, callback) => {
    last += 1;
    waiting.set(last, callback);
    send(last, json);
  };
})();
)";

// How many selectors go in one rule of the blocker's stylesheet.
constexpr size_t kSelectorsPerRule = 64;

// Puts in what the blocker said of the frame's page (docs/blocking.md, Parts of a page), at
// document start, before any script of the page's: the parts it hides, as a stylesheet of
// the user's, whose !important wins over the page's own and which no page script can
// take out; the scripts it runs in the page's own world; and the watcher, in a world of its
// own, which asks the blocker about the classes and ids the page has, through the browser,
// and whose answers the engine hides in the same way before handing them to it. The
// browser tells the frame before the page commits (BlockerFrame), and tells it nothing
// where there is no blocker or it is off for the page, so then nothing runs. Where a list
// says generichide for the page, only the watcher doesn't run.
class PageParts : public content::RenderFrameObserver, public mojom::BlockerFrame {
 public:
  explicit PageParts(content::RenderFrame* frame)
      : content::RenderFrameObserver(frame), frame_(frame) {
    frame->GetAssociatedInterfaceRegistry()->AddInterface<mojom::BlockerFrame>(
        base::BindRepeating(&PageParts::Bind, base::Unretained(this)));
    Frames()[frame] = this;
  }
  ~PageParts() override { Frames().erase(frame_); }

  static PageParts* Of(content::RenderFrame* frame) {
    auto it = Frames().find(frame);
    return it == Frames().end() ? nullptr : it->second;
  }

  void SetPage(const std::string& url, const std::string& parts) override {
    told_ = true;
    url_ = url;
    parts_ = parts;
  }

  // The watcher's world's context is made as the watcher first runs there: its function
  // goes in then, and in no other world.
  void DidCreateScriptContext(v8::Local<v8::Context> context,
                              int32_t world_id) override {
    if (world_id != kBlockerWorld) {
      return;
    }
    v8::Isolate* isolate = v8::Isolate::GetCurrent();
    v8::HandleScope handles(isolate);
    v8::Context::Scope scope(context);
    v8::Local<v8::Function> send;
    if (!v8::Function::New(context, &PageParts::FromWatcher).ToLocal(&send)) {
      return;
    }
    context->Global()
        ->Set(context, v8::String::NewFromUtf8Literal(isolate, "__pbBlockerSend"), send)
        .Check();
  }

  // Answers still on their way are for the document that has gone.
  void DidCommitProvisionalLoad(ui::PageTransition transition) override {
    watching_ = false;
    ++document_;
  }

  void AtDocumentStart() {
    blink::WebLocalFrame* frame = render_frame()->GetWebFrame();
    if (!told_ || GURL(frame->GetDocument().Url()).spec() != url_) {
      return;
    }
    told_ = false;
    std::optional<base::DictValue> parts =
        parts_.empty() ? std::nullopt : base::JSONReader::ReadDict(parts_, base::JSON_PARSE_RFC);
    parts_.clear();
    std::vector<std::string> scripts;
    bool generichide = false;
    if (parts) {
      base::flat_set<std::string> exceptions;
      for (const std::string& selector : Strings(parts->FindList("exceptions"))) {
        exceptions.insert(selector);
      }
      std::vector<std::string> hide;
      for (std::string& selector : Strings(parts->FindList("hide"))) {
        if (!exceptions.contains(selector)) {
          hide.push_back(std::move(selector));
        }
      }
      Hide(hide);
      // The procedural actions (:has-text and the like, which no stylesheet can say) aren't
      // carried out yet; their parts stay shown.
      scripts = Strings(parts->FindList("scripts"));
      generichide = parts->FindBool("generichide").value_or(false);
    }
    const std::string watcher = blocker_client::Watcher();
    if (!generichide && !watcher.empty()) {
      watching_ = true;
      frame->ExecuteScriptInIsolatedWorld(
          kBlockerWorld,
          blink::WebScriptSource(
              blink::WebString::FromUtf8(std::string(kBlockerBridge) + watcher)),
          blink::BackForwardCacheAware::kAllow);
    }
    // The page's own world last: a script there may take the frame away, and this with it.
    base::WeakPtr<PageParts> alive = weak_factory_.GetWeakPtr();
    for (const std::string& script : scripts) {
      if (!alive) {
        return;
      }
      frame->ExecuteScript(blink::WebScriptSource(blink::WebString::FromUtf8(script)));
    }
  }

  void OnDestruct() override { delete this; }

 private:
  static base::flat_map<content::RenderFrame*, PageParts*>& Frames() {
    static base::NoDestructor<base::flat_map<content::RenderFrame*, PageParts*>> frames;
    return *frames;
  }

  // The strings of a JSON list; none for no list.
  static std::vector<std::string> Strings(const base::ListValue* list) {
    std::vector<std::string> strings;
    if (!list) {
      return strings;
    }
    for (const base::Value& v : *list) {
      if (v.is_string()) {
        strings.push_back(v.GetString());
      }
    }
    return strings;
  }

  void Bind(mojo::PendingAssociatedReceiver<mojom::BlockerFrame> receiver) {
    receiver_.reset();
    receiver_.Bind(std::move(receiver));
  }

  // Hides what the selectors match, in a stylesheet of the user's. A selector the engine
  // can't read voids the rule it is in, so they go in rules of a few dozen, and one bad
  // selector leaves the others working. One with a brace or a comment's start in it could
  // end its rule early or swallow the rules after it, so it is left out.
  void Hide(const std::vector<std::string>& selectors) {
    std::string css;
    size_t in_rule = 0;
    for (const std::string& selector : selectors) {
      if (selector.empty() || selector.find_first_of("{}") != std::string::npos ||
          selector.find("/*") != std::string::npos) {
        continue;
      }
      if (in_rule) {
        css += ",\n";
      }
      css += selector;
      if (++in_rule == kSelectorsPerRule) {
        css += " { display: none !important; }\n";
        in_rule = 0;
      }
    }
    if (in_rule) {
      css += " { display: none !important; }\n";
    }
    if (css.empty()) {
      return;
    }
    render_frame()->GetWebFrame()->GetDocument().InsertStyleSheet(
        blink::WebString::FromUtf8(css), nullptr, blink::WebCssOrigin::kUser);
  }

  // The watcher's send(id, json), called in its own world: to the browser's blocker, for
  // the frame whose context called, found again each time.
  static void FromWatcher(const v8::FunctionCallbackInfo<v8::Value>& info) {
    if (info.Length() != 2 || !info[0]->IsNumber() || !info[1]->IsString()) {
      return;
    }
    blink::WebLocalFrame* web = blink::WebLocalFrame::FrameForCurrentContext();
    content::RenderFrame* frame = web ? content::RenderFrame::FromWebFrame(web) : nullptr;
    PageParts* parts = frame ? Of(frame) : nullptr;
    if (!parts || !parts->watching_) {
      return;
    }
    const int64_t id = static_cast<int64_t>(info[0].As<v8::Number>()->Value());
    v8::String::Utf8Value query(info.GetIsolate(), info[1]);
    blocker_client::Hide(
        GURL(web->GetDocument().Url()).spec(), std::string(*query, query.length()),
        base::BindOnce(&PageParts::Answered, parts->weak_factory_.GetWeakPtr(),
                       parts->document_, id));
  }

  // The blocker's answer to the watcher's question id: hidden here, then handed to it.
  void Answered(uint64_t document, int64_t id, const std::string& selectors) {
    if (document != document_ || !watching_) {
      return;
    }
    std::optional<base::Value> list = base::JSONReader::Read(selectors, base::JSON_PARSE_RFC);
    if (list && list->is_list()) {
      Hide(Strings(&list->GetList()));
    }
    const std::string code =
        "globalThis.__pbBlockerAnswer && globalThis.__pbBlockerAnswer(" +
        base::NumberToString(id) + ", " + base::GetQuotedJSONString(selectors) + ");";
    render_frame()->GetWebFrame()->ExecuteScriptInIsolatedWorld(
        kBlockerWorld, blink::WebScriptSource(blink::WebString::FromUtf8(code)),
        blink::BackForwardCacheAware::kAllow);
  }

  // Its frame, the key it is found by, which outlives its observers' notice.
  const raw_ptr<content::RenderFrame> frame_;
  // What the browser said, for the page at url_, until the document starts.
  bool told_ = false;
  std::string url_;
  std::string parts_;
  // Whether the watcher runs in the document, which is the document_'th of the frame.
  bool watching_ = false;
  uint64_t document_ = 0;
  mojo::AssociatedReceiver<mojom::BlockerFrame> receiver_{this};
  base::WeakPtrFactory<PageParts> weak_factory_{this};
};

}  // namespace

#if BUILDFLAG(USE_BROWSER_SPELLCHECKER)
namespace {

// SpellCheck asks here for Chrome's dictionaries: we have none, the system's checker has its own.
class NoInterfaces : public service_manager::LocalInterfaceProvider {
 public:
  void GetInterface(const std::string& name,
                    mojo::ScopedMessagePipeHandle pipe) override {}
};

// Blink leaves a password field out, unless the page asks for it with spellcheck="true": then
// it would send the password itself, on Android to another app. Here it never goes, nor once the
// page shows it as plain text: checking is off while such a field has the keyboard, and Blink
// checks an input only while it has.
class SpellChecks : public SpellCheckProvider {
 public:
  SpellChecks(content::RenderFrame* frame, SpellCheck* spell_check)
      : SpellCheckProvider(frame, spell_check), spell_check_(spell_check) {}

 private:
  bool IsSpellCheckingEnabled() const override {
    const auto field = render_frame()
                           ->GetWebFrame()
                           ->GetDocument()
                           .FocusedElement()
                           .DynamicTo<blink::WebFormControlElement>();
    return spell_check_->IsSpellcheckEnabled() &&
           !(field && field.FormControlTypeForAutofill() ==
                          blink::mojom::FormControlType::kInputPassword);
  }

  const raw_ptr<SpellCheck> spell_check_;
};

}  // namespace
#endif

RendererClient::RendererClient() {
  block_rules::SetFromCommandLine(*base::CommandLine::ForCurrentProcess());
}

RendererClient::~RendererClient() = default;

void RendererClient::RenderThreadStarted() {
  static base::NoDestructor<Rules> rules;
  content::RenderThread::Get()->AddObserver(rules.get());
  Reporter::Get().Start();
  blocker_client::Start();
#if BUILDFLAG(IS_ANDROID)
  // navigator.share, which Blink leaves off for an app with no share service: ours is
  // WebShare.java.
  blink::WebRuntimeFeatures::EnableWebShare(true);
#endif
  // The page scripts' worlds and the blocker's watcher's, named for whoever looks at a
  // page's worlds.
  blink::WebIsolatedWorldInfo forms_world;
  forms_world.human_readable_name = blink::WebString::FromUtf8("Project B forms");
  forms_world.stable_id = blink::WebString::FromUtf8("project-b-forms");
  blink::SetIsolatedWorldInfo(kFormsWorld, forms_world);
  blink::WebIsolatedWorldInfo translate_world;
  translate_world.human_readable_name = blink::WebString::FromUtf8("Project B translate");
  translate_world.stable_id = blink::WebString::FromUtf8("project-b-translate");
  blink::SetIsolatedWorldInfo(kTranslateWorld, translate_world);
  blink::WebIsolatedWorldInfo blocker_world;
  blocker_world.human_readable_name = blink::WebString::FromUtf8("Project B blocker");
  blocker_world.stable_id = blink::WebString::FromUtf8("project-b-blocker");
  blink::SetIsolatedWorldInfo(kBlockerWorld, blocker_world);
}

void RendererClient::RenderFrameCreated(content::RenderFrame* render_frame) {
  // Each goes with the frame, as its observer.
  new Sparks(render_frame);
  new PageScripts(render_frame);
  new PageParts(render_frame);
  // A document's messages (engine/browser/documents.h). A frame whose tab isn't one gets none.
  new js_injection::JsCommunication(render_frame);
  printing::Attach(render_frame);
#if BUILDFLAG(USE_BROWSER_SPELLCHECKER)
  // The red underlines (browser/spelling.h). One SpellCheck for the process, as Chrome has it.
  static base::NoDestructor<NoInterfaces> none;
  static base::NoDestructor<SpellCheck> spell_check(none.get());
  new SpellChecks(render_frame, spell_check.get());
#endif
}

void RendererClient::RunScriptsAtDocumentStart(content::RenderFrame* render_frame) {
  // The page scripts first, the form script before the rest, before any script of the
  // page's or of the person's runs; then what the blocker hides and runs in the page,
  // before the person's sparks.
  if (PageScripts* scripts = PageScripts::Of(render_frame)) {
    scripts->AtDocumentStart();
  }
  if (PageParts* parts = PageParts::Of(render_frame)) {
    parts->AtDocumentStart();
  }
  if (Sparks* sparks = Sparks::Of(render_frame)) {
    sparks->AtDocumentStart();
  }
}

void RendererClient::RunScriptsAtDocumentEnd(content::RenderFrame* render_frame) {
  if (Sparks* sparks = Sparks::Of(render_frame)) {
    sparks->AtDocumentEnd();
  }
}

std::unique_ptr<blink::URLLoaderThrottleProvider>
RendererClient::CreateURLLoaderThrottleProvider(
    blink::URLLoaderThrottleProviderType provider_type) {
  return std::make_unique<BlockThrottleProvider>();
}

}  // namespace project_b
