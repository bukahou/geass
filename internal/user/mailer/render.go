package mailer

import (
	"bytes"
	"fmt"
	"html/template"
)

// TemplateData 是邮件模板的渲染数据 (verify + reset 共用同结构)。
type TemplateData struct {
	Username string
	Link     string // 含 token 的完整 URL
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
