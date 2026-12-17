#ifndef PROJECT_B_ENGINE_ANDROID_PASSKEYS_ANDROID_H_
#define PROJECT_B_ENGINE_ANDROID_PASSKEYS_ANDROID_H_

#include <cstdint>
#include <string>

namespace content {
class BrowserContext;
}  // namespace content

namespace project_b {

// Go's answer_passkey on a phone: what the person did at request id's step, or Go's answer
// to our own passkeys, to the frame's authenticator in Java (Passkeys.java).
void AnswerPasskey(int64_t id, const std::string& action, const std::string& text);

// Go's answer_computer: the QR code a computer's browser shows was read, and id is Go's own
// for the request (docs/passkeys.md, A computer's QR code). In place of the one before it.
void AnswerComputer(content::BrowserContext* context, int64_t id, const std::string& code);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_ANDROID_PASSKEYS_ANDROID_H_
