#ifndef PROJECT_B_ENGINE_COMMON_MAIN_DELEGATE_H_
#define PROJECT_B_ENGINE_COMMON_MAIN_DELEGATE_H_

#include <memory>
#include <optional>
#include <string>
#include <variant>

#include "build/build_config.h"
#include "content/public/app/content_main_delegate.h"
#include "project_b/engine/buildflags/buildflags.h"

namespace content {
class ContentClient;
}

#if BUILDFLAG(PB_EXTENSIONS)
namespace extensions {
class ExtensionsClient;
}
#endif

namespace project_b {

// What content needs at startup in every process. The main binary adds the browser
// side on top; the helper uses this as it is.
class MainDelegate : public content::ContentMainDelegate {
 public:
  MainDelegate();
  MainDelegate(const MainDelegate&) = delete;
  MainDelegate& operator=(const MainDelegate&) = delete;
  ~MainDelegate() override;

 protected:
  // Content asks for it before the start on Android, where it declares the schemes as the
  // library loads, and as the start begins elsewhere.
  content::ContentClient* CreateContentClient() override;
  std::optional<int> BasicStartupComplete() override;
  void PreSandboxStartup() override;
#if BUILDFLAG(IS_LINUX)
  // A zygote's child starts crashpad once it is forked, as content_shell's does.
  void ZygoteForked() override;
#endif
  // Every renderer refuses blocked hosts; with extensions it also runs theirs.
  content::ContentRendererClient* CreateContentRendererClient() override;
  // A utility process runs the print compositor, and with extensions their unzipping.
  content::ContentUtilityClient* CreateContentUtilityClient() override;
#if BUILDFLAG(IS_ANDROID)
  std::variant<int, content::MainFunctionParams> RunProcess(
      const std::string& process_type,
      content::MainFunctionParams main_function_params) override;
#endif

 private:
  std::unique_ptr<content::ContentRendererClient> renderer_client_;
  std::unique_ptr<content::ContentUtilityClient> utility_client_;
#if BUILDFLAG(PB_EXTENSIONS)
  std::unique_ptr<extensions::ExtensionsClient> extensions_client_;
#endif
  // Last, so it goes first: it holds raw_ptrs to the clients above (content's renderer_ and
  // utility_), which may not outlive what they point at. Gone before them, it never dangles.
  std::unique_ptr<content::ContentClient> content_client_;
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_COMMON_MAIN_DELEGATE_H_
