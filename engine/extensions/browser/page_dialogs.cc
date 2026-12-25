#include "project_b/engine/extensions/browser/page_dialogs.h"

#include <memory>
#include <string>
#include <utility>

#include "base/functional/bind.h"
#include "base/location.h"
#include "base/memory/weak_ptr.h"
#include "components/javascript_dialogs/app_modal_dialog_controller.h"
#include "components/javascript_dialogs/app_modal_dialog_manager.h"
#include "components/javascript_dialogs/app_modal_dialog_view.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"

namespace project_b {

namespace {

// A dialog that answers itself. It owns itself, as AppModalDialogManager asks, and goes
// with its answer, or before it when the page that asked has gone.
class AnsweredDialog : public javascript_dialogs::AppModalDialogView {
 public:
  explicit AnsweredDialog(
      std::unique_ptr<javascript_dialogs::AppModalDialogController> controller)
      : controller_(std::move(controller)) {}
  AnsweredDialog(const AnsweredDialog&) = delete;
  AnsweredDialog& operator=(const AnsweredDialog&) = delete;

 private:
  ~AnsweredDialog() override = default;

  // On a task of its own: the page's question is still being asked here, and one that asks
  // in a loop leaves the app its turn between two answers.
  void ShowAppModalDialog() override {
    content::GetUIThreadTaskRunner({})->PostTask(
        FROM_HERE,
        base::BindOnce(&AnsweredDialog::Answer, weak_factory_.GetWeakPtr()));
  }
  void ActivateAppModalDialog() override {}
  void CloseAppModalDialog() override { delete this; }
  void AcceptAppModalDialog() override {
    controller_->OnAccept(std::u16string(), /*suppress_js_messages=*/false);
    delete this;
  }
  void CancelAppModalDialog() override {
    controller_->OnCancel(/*suppress_js_messages=*/false);
    delete this;
  }
  bool IsShowing() const override { return true; }

  // Cancel would keep a page that asks before it is left.
  void Answer() {
    if (controller_->is_before_unload_dialog()) {
      AcceptAppModalDialog();
    } else {
      CancelAppModalDialog();
    }
  }

  const std::unique_ptr<javascript_dialogs::AppModalDialogController> controller_;
  base::WeakPtrFactory<AnsweredDialog> weak_factory_{this};
};

}  // namespace

void AnswerExtensionPageDialogs() {
  javascript_dialogs::AppModalDialogManager::GetInstance()
      ->SetNativeDialogFactory(base::BindRepeating(
          [](std::unique_ptr<javascript_dialogs::AppModalDialogController>
                 controller) -> javascript_dialogs::AppModalDialogView* {
            return new AnsweredDialog(std::move(controller));
          }));
}

}  // namespace project_b
