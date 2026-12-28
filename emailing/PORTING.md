# Porting sheet: Volo.Abp.Emailing, Volo.Abp.MailKit → `cairn/emailing`

- **Original**: `framework/src/Volo.Abp.Emailing`, `framework/src/Volo.Abp.MailKit`, `framework/test/Volo.Abp.Emailing.Tests`, `framework/test/Volo.Abp.MailKit.Tests` in `abpframework/abp`, tag 11.0.1
- **Serves**: emails that a module sends to people, such as an invitation, which Mailpit can receive during development

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `IEmailSender.SendAsync(to, subject, body, isBodyHtml)` | Adapted | `emailing.Sender`, one method: `Send(ctx, Message) error`. `Message` has `To`, `Subject`, `Text` and `HTML` instead of one body and a flag. Asked for: "MIME messages (HTML and text parts)" |
| `BuildMailMessage` refuses an invalid address, whatever the provider (`EmailSenderBase`) | Adapted | `Message.Validate`, which every provider calls first and which returns the error. Patterns: base class inheritance, `BusinessException` |
| `NormalizeMailAsync`: default sender when there is none, UTF-8 everywhere | Adapted | The SMTP provider always sets the configured sender, and encodes in UTF-8. Patterns: base class inheritance |
| `IEmailSenderConfiguration`, `ISmtpEmailSenderConfiguration`, `EmailSettingNames`: default from address and name, host, port, user name, password | Adapted | `smtp.Config`, given to `smtp.NewSender`. Patterns: `IOptions<T>`; abp-infrastructure: no settings |
| `Smtp.UseDefaultCredentials` (true by default, and then MailKit does not authenticate) | Adapted | No `Username`: no authentication. Patterns: `IOptions<T>` |
| `Smtp.EnableSsl`, `AbpMailKitOptions.SecureSocketOption` | Adapted | `Config.Security`: `StartTLSWhenAvailable` (the default, as in ABP), `StartTLS` (required) or `ImplicitTLS`. MailKit's `None` and `Auto` are dropped: nothing asks for a connection in clear when encryption is offered, and guessing from the port hides the choice. go-mail does all three |
| `MailKitSmtpEmailSender`: one connection per email, a generated `Message-ID` | Adapted | `smtp.Sender` on `wneessen/go-mail` v0.8.2. Asked for: "The SMTP provider uses go-mail" |
| `NullEmailSender`: a warning, then the recipient, subject and body at the debug level | Adapted | `logging.Sender`, on `log/slog`, with the content in one record. Asked for: "The logging provider records the email without sending it" |
| Choice of the provider (`ReplaceServices`), `AbpEmailingModule`, `AbpMailKitModule` | Adapted | The host calls one provider's constructor. Patterns: DI container |
| `SmtpEmailSender` on `System.Net.Mail`, `Smtp.Domain` | Dropped | ABP itself advises MailKit instead; the domain is only used there, for Windows authentication |
| `SendAsync(from, …)`, `SendAsync(MailMessage, normalize)` | Dropped | Every email comes from the configured sender |
| `AdditionalEmailSendingArgs` (CC, attachments, extra properties), `EmailAttachment` | Dropped | No module uses them |
| `QueueAsync`, `BackgroundEmailSendingJob` | Dropped | Background jobs are out of scope: an email is sent from the unit of work's `OnCompleted` (abp-infrastructure) |
| `BuildClientAsync`, `IMailKitSmtpEmailSender`, `ISmtpEmailSender` | Dropped | They expose the library's client; nothing needs it |
| `StandardEmailTemplates`, `Layout.tpl`, `Message.tpl` | Dropped | Text templating is not ported: the module that sends an email writes its content |
| Default values and definitions of the settings, their encryption and localization | Dropped | Settings are out of scope; the host gives every value |
| Tenant of a queued email | Dropped | Multi-tenancy is out of scope |

## Behaviour to reproduce

- An invalid recipient fails with either provider, and nothing is sent or logged as an email (`EmailSenderBase.cs`, `BuildMailMessage`; `System.Net.Mail` parses the address). A display name is accepted: `Bob <bob@example.test>`.
- A subject with a line break is refused (`System.Net.Mail.MailMessage.Subject`, which `BuildMailMessage` sets).
- Without a TLS option, STARTTLS is used when the server offers it, and the email goes in clear otherwise; `EnableSsl` is TLS from the first byte (`MailKitSmtpEmailSender.cs`, `GetSecureSocketOption`).
- A missing host, port, sender or password is an error (`EmailSenderConfiguration.cs`, `GetNotEmptySettingValueAsync`).
- A server that refuses the connection, the credentials or the email makes `Send` fail (`MailKitSmtpEmailSender.cs`; ABP's own tests of it are commented out).

## Differences a user of ABP would not expect

- A wrong configuration fails when the host builds the sender, not when the first email is sent.
- `To` is one address; `System.Net.Mail` also takes several, separated by commas.
- `net/mail` decides what an address is. It refuses some that `validation.Email` accepts, as ABP's attribute does: a dot at the start or end of the part before the `@`, or two in a row. A route taking an email keeps huma's `format:"email"` too.
- The sender's display name may be left out.
- On a connection without TLS, a password is never sent in a readable form: authentication fails if the server offers nothing better.
- `ctx` interrupts only the connection. Once connected, go-mail gives 15 seconds to each stage: opening the session, sending the email, ending the session.
- The email counts as sent once the server has accepted it: a failure while ending the session is not reported, so that nobody sends the email again.
