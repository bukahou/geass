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
	Code     string // 6 位数字验证码 (register 用)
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
