package mailer

import (
	"bytes"
	"fmt"
	"html/template"
)

// TemplateData 是邮件模板的渲染数据 (verify + reset + register 共用同结构)。
type TemplateData struct {
	Username string
	Link     string // 含 token 的完整 URL (verify / reset 用)
	Code     string // 6 位数字验证码 (register / reset / change_email 用)
	// NewAddress 改邮箱通知里的新地址 (email_changed_notice 用)。
	NewAddress string
}

// RenderRegisterCode 渲染注册验证码模板。
func RenderRegisterCode(data TemplateData) (subject, htmlBody string, err error) {
	htmlBody, err = renderTemplate("register_code.html.tmpl", data)
	if err != nil {
		return "", "", err
	}
	return "【Geass V2】注册验证码", htmlBody, nil
}

// RenderResetCode 渲染重置密码验证码模板。
func RenderResetCode(data TemplateData) (subject, htmlBody string, err error) {
	htmlBody, err = renderTemplate("reset_code.html.tmpl", data)
	if err != nil {
		return "", "", err
	}
	return "【Geass V2】重置密码验证码", htmlBody, nil
}

// RenderVerifyEmail 渲染邮箱验证模板。
func RenderVerifyEmail(data TemplateData) (subject, htmlBody string, err error) {
	htmlBody, err = renderTemplate("verify_email.html.tmpl", data)
	if err != nil {
		return "", "", err
	}
	return "【Geass V2】请验证你的邮箱", htmlBody, nil
}

// RenderResetPassword 渲染密码重置模板。
func RenderResetPassword(data TemplateData) (subject, htmlBody string, err error) {
	htmlBody, err = renderTemplate("reset_password.html.tmpl", data)
	if err != nil {
		return "", "", err
	}
	return "【Geass V2】重置你的密码", htmlBody, nil
}

func renderTemplate(name string, data TemplateData) (string, error) {
	tmpl, err := template.ParseFS(Templates, "templates/"+name)
	if err != nil {
		return "", fmt.Errorf("解析邮件模板 %s 失败: %w", name, err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("渲染邮件模板 %s 失败: %w", name, err)
	}
	return buf.String(), nil
}

// RenderEmailChangeCode 改邮箱: 发往【新地址】的验证码。
func RenderEmailChangeCode(data TemplateData) (subject, htmlBody string, err error) {
	htmlBody, err = renderTemplate("email_change_code.html.tmpl", data)
	if err != nil {
		return "", "", err
	}
	return "【Geass】验证你的新邮箱", htmlBody, nil
}

// RenderEmailChangedNotice 改邮箱: 发往【旧地址】的通知 (18.5.1 ②)。
//
// ⚠️ 这是受害者唯一能知道"恢复地址被改了"的渠道。
func RenderEmailChangedNotice(data TemplateData) (subject, htmlBody string, err error) {
	htmlBody, err = renderTemplate("email_changed_notice.html.tmpl", data)
	if err != nil {
		return "", "", err
	}
	return "【Geass】你的账号邮箱已更改", htmlBody, nil
}

// RenderExistingAccountNotice 有人用已注册的邮箱申请注册/绑定: 发给邮箱主人的通知。
//
// ⭐ 防枚举的另一半: 请求方得不到"这个邮箱被注册过", 而真正的主人知道有人在试。
func RenderExistingAccountNotice(data TemplateData) (subject, htmlBody string, err error) {
	htmlBody, err = renderTemplate("existing_account_notice.html.tmpl", data)
	if err != nil {
		return "", "", err
	}
	return "【Geass】这个邮箱已经有账号了", htmlBody, nil
}
