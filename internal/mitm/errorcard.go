package mitm

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"cursor-inner/internal/config"
	"cursor-inner/internal/i18n"
	"cursor-inner/internal/protox"
	"cursor-inner/internal/provider"
)

// ErrorCardOptions 为原生 Cursor 错误卡片补充运行期上下文（本地配置页地址、分组套餐与时钟）。
type ErrorCardOptions struct {
	SettingsURL string
	Group       *config.Group
	Now         time.Time
	Loc         *time.Location
}

var leadingStatusCodePrefix = regexp.MustCompile(`^<\d{3}>\s*`)

// BuildErrorCard 把自定义模型调用失败整理成 Cursor 原生错误卡片（aiserver.v1.ErrorDetails），
// 含可读标题、Markdown 正文（含本地化重置时间与精简诊断信息）及原生快捷按钮。
func BuildErrorCard(err error, model config.Model, opts ErrorCardOptions) protox.ErrorCard {
	name := display(model)
	if name == "" {
		name = i18n.T("当前自定义模型", "this custom model").String()
	}
	modelsLink := modelsSettingsURL(opts.SettingsURL)
	retries := provider.Retries(err)

	var api *provider.APIError
	isAPI := errors.As(err, &api)

	card := protox.ErrorCard{
		ShowRequestID:       false,
		ShouldShowImmediate: true,
		AdditionalInfo:      map[string]string{"hideKeybindings": "true"},
	}

	switch {
	case provider.IsQuotaExhausted(err):
		card.Title = i18n.Tf("自定义模型 %s 额度用完了", "Custom model %s is out of quota", name).String()
		card.ActionRequired = "quota"
		activePlan, otherPlans := groupPlanNames(opts.Group)

		rawText := err.Error()
		if isAPI {
			rawText = api.Detail + " " + api.Text
		}
		resetAt, resetRaw, hasReset := provider.ParseResetTime(rawText, opts.Now, opts.Loc)

		var paras []string
		switch {
		case hasReset && activePlan != "":
			paras = append(paras, i18n.Tf(
				"当前套餐 **%s** 的额度已用完，预计 **%s**（本地时间）重置（原值 `%s`）。",
				"Quota for plan **%s** is exhausted. Expected reset: **%s** local time (`%s`).",
				activePlan, resetAt.Format("2006-01-02 15:04"), resetRaw,
			).String())
		case hasReset:
			paras = append(paras, i18n.Tf(
				"当前接口的套餐或账户额度已用完，预计 **%s**（本地时间）重置（原值 `%s`）。",
				"Quota for this model endpoint is exhausted. Expected reset: **%s** local time (`%s`).",
				resetAt.Format("2006-01-02 15:04"), resetRaw,
			).String())
		case activePlan != "":
			paras = append(paras, i18n.Tf(
				"当前套餐 **%s** 的余额或额度已用完。",
				"Balance or quota for plan **%s** is exhausted.",
				activePlan,
			).String())
		default:
			paras = append(paras, i18n.T(
				"当前接口的账户余额或额度已用完。",
				"The account balance or quota for this model endpoint is exhausted.",
			).String())
		}

		if len(otherPlans) > 0 {
			paras = append(paras, i18n.Tf(
				"同组还配置了 **%s**，点击下方按钮去模型页切换套餐后即可重试，或直接改用其他模型继续。",
				"This group also has **%s**. Open Model Settings to switch plans and retry, or pick another model.",
				strings.Join(otherPlans, " / "),
			).String())
		} else {
			paras = append(paras, i18n.T(
				"可前往模型配置页更换套餐或接口，或直接切换其他模型继续对话。",
				"Open Model Settings to change your plan or endpoint, or switch to another model to continue.",
			).String())
		}

		if meta := formatCardMeta(api, err, !hasReset); meta != "" {
			paras = append(paras, meta)
		}
		card.Detail = strings.Join(paras, "\n\n")

		if len(otherPlans) > 0 && modelsLink != "" {
			card.IsRetryable = true
			card.Buttons = []protox.ErrorButton{
				{Label: i18n.T("去模型页切套餐", "Switch Plan").String(), URL: modelsLink},
			}
		} else {
			card.IsRetryable = false
			if modelsLink != "" {
				card.Buttons = append(card.Buttons, protox.ErrorButton{
					Label: i18n.T("打开模型配置", "Model Settings").String(),
					URL:   modelsLink,
				})
			}
			card.Buttons = append(card.Buttons, protox.ErrorButton{
				Label:       i18n.T("切换至 Auto", "Switch to Auto").String(),
				SwitchModel: "default",
			})
		}

	case isAPI && api.Kind == provider.KindAuth:
		card.Title = i18n.Tf("自定义模型 %s 密钥被拒绝", "Custom model %s rejected the API key", name).String()
		card.ActionRequired = "config"
		card.IsRetryable = true
		paras := []string{
			i18n.T(
				"请检查该模型的 API Key 和接口地址是否正确，修改后点击重试。",
				"Check this model's API key and base URL in Model Settings, then retry.",
			).String(),
		}
		if meta := formatCardMeta(api, err, true); meta != "" {
			paras = append(paras, meta)
		}
		card.Detail = strings.Join(paras, "\n\n")
		if modelsLink != "" {
			card.Buttons = []protox.ErrorButton{
				{Label: i18n.T("打开模型配置", "Model Settings").String(), URL: modelsLink},
			}
		}

	case isAPI && api.Kind == provider.KindRateLimit:
		card.Title = i18n.Tf("自定义模型 %s 请求限流（429）", "Custom model %s rate limited (429)", name).String()
		card.ActionRequired = "rate_limit"
		card.IsRetryable = true
		var hint string
		if retries > 0 {
			hint = i18n.Tf(
				"上游接口触发频率限制，已自动重试 %d 次仍未恢复。请稍后点击重试，或切换其他模型继续。",
				"The upstream endpoint is rate-limiting requests (retried %d times). Wait a moment and retry, or switch models.",
				retries,
			).String()
		} else {
			hint = i18n.T(
				"上游接口触发频率限制，请稍后点击重试，或切换其他模型继续。",
				"The upstream endpoint is rate-limiting requests. Wait a moment and retry, or switch models.",
			).String()
		}
		paras := []string{hint}
		if meta := formatCardMeta(api, err, true); meta != "" {
			paras = append(paras, meta)
		}
		card.Detail = strings.Join(paras, "\n\n")
		card.Buttons = []protox.ErrorButton{
			{Label: i18n.T("切换至 Auto", "Switch to Auto").String(), SwitchModel: "default"},
		}

	case isAPI && api.Kind == provider.KindContextOverflow:
		card.Title = i18n.Tf("对话过长，%s 放不下", "This chat is too long for %s", name).String()
		card.ActionRequired = "context_overflow"
		card.IsRetryable = false
		paras := []string{
			i18n.T(
				"当前上下文已超出模型上限，自动压缩后仍放不下。建议新开对话，或切换更大上下文的模型。",
				"This conversation exceeds the model's context limit even after compression. Start a new chat or switch to a larger-context model.",
			).String(),
		}
		if meta := formatCardMeta(api, err, true); meta != "" {
			paras = append(paras, meta)
		}
		card.Detail = strings.Join(paras, "\n\n")
		card.Buttons = []protox.ErrorButton{
			{Label: i18n.T("切换至 Auto", "Switch to Auto").String(), SwitchModel: "default"},
		}

	case isAPI && api.Kind == provider.KindBadRequest:
		card.Title = i18n.Tf("自定义模型 %s 拒绝了这次请求", "Custom model %s rejected the request", name).String()
		card.ActionRequired = "config"
		card.IsRetryable = false
		paras := []string{
			i18n.T(
				"上游接口认为这次请求不合法，直接重试通常不会成功。请检查模型配置，或换一个模型继续。",
				"The provider rejected this request as invalid, so retrying will not help. Check the model settings or pick another model.",
			).String(),
		}
		if meta := formatCardMeta(api, err, true); meta != "" {
			paras = append(paras, meta)
		}
		card.Detail = strings.Join(paras, "\n\n")
		if modelsLink != "" {
			card.Buttons = append(card.Buttons, protox.ErrorButton{
				Label: i18n.T("打开模型配置", "Model Settings").String(),
				URL:   modelsLink,
			})
		}
		card.Buttons = append(card.Buttons, protox.ErrorButton{
			Label:       i18n.T("切换至 Auto", "Switch to Auto").String(),
			SwitchModel: "default",
		})

	case isAPI && api.Kind == provider.KindEmpty:
		card.Title = i18n.Tf("自定义模型 %s 未返回内容", "Custom model %s returned no content", name).String()
		card.ActionRequired = "provider_error"
		card.IsRetryable = true
		var hint string
		if api.Compacted {
			hint = i18n.T(
				"上游空回复，可能上下文或图片过多（已自动精简旧图片重试仍为空）。请重试或新开对话。",
				"The upstream model returned an empty reply even after dropping older images. Retry or start a new chat.",
			).String()
		} else {
			hint = i18n.T(
				"上游接口正常结束但没有返回内容，请点击重试。",
				"The upstream stream ended without returning any content. Please try again.",
			).String()
		}
		paras := []string{hint}
		if meta := formatCardMeta(api, err, false); meta != "" {
			paras = append(paras, meta)
		}
		card.Detail = strings.Join(paras, "\n\n")

	case isAPI && (api.Kind == provider.KindTimeout || api.Kind == provider.KindTransport || api.Kind == provider.KindServer):
		if api.Kind == provider.KindServer {
			card.Title = i18n.Tf("自定义模型 %s 服务端异常", "Custom model %s server error", name).String()
		} else {
			card.Title = i18n.Tf("暂时连不上自定义模型 %s", "Can't reach custom model %s right now", name).String()
		}
		card.ActionRequired = "provider_error"
		card.IsRetryable = true
		var hint string
		if retries > 0 {
			hint = i18n.Tf(
				"已自动重试 %d 次仍然失败。请检查网络、代理和上游服务状态后重试。",
				"Failed after %d automatic retries. Check your network, proxy, and provider status, then try again.",
				retries,
			).String()
		} else {
			hint = i18n.T(
				"请检查网络、代理和上游服务状态后重试。",
				"Check your network, proxy, and provider status, then try again.",
			).String()
		}
		paras := []string{hint}
		if meta := formatCardMeta(api, err, true); meta != "" {
			paras = append(paras, meta)
		}
		card.Detail = strings.Join(paras, "\n\n")

	default:
		card.Title = i18n.Tf("自定义模型 %s 调用失败", "Custom model %s failed", name).String()
		card.ActionRequired = "provider_error"
		card.IsRetryable = true
		paras := []string{
			i18n.T(
				"请检查模型设置或稍后重试。",
				"Check this model's settings in cursor-inner or try again later.",
			).String(),
		}
		if why := strings.TrimSpace(provider.Explain(err)); why != "" {
			paras = append(paras, why)
		}
		card.Detail = strings.Join(paras, "\n\n")
		if modelsLink != "" {
			card.Buttons = []protox.ErrorButton{
				{Label: i18n.T("打开模型配置", "Model Settings").String(), URL: modelsLink},
			}
		}
	}

	return card
}

func modelsSettingsURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return ""
	}
	return base + "/#models"
}

func groupPlanNames(g *config.Group) (activeName string, otherNames []string) {
	if g == nil {
		return "", nil
	}
	norm := g.Normalize()
	if len(norm.Profiles) <= 1 {
		// 仅有一套默认配方时，不强调“套餐”二字，避免把普通分组名误当作套餐名。
		return "", nil
	}
	active := norm.Active()
	activeName = strings.TrimSpace(active.Name)
	for _, p := range norm.Profiles {
		if p.ID == active.ID {
			continue
		}
		if n := strings.TrimSpace(p.Name); n != "" {
			otherNames = append(otherNames, n)
		}
	}
	return activeName, otherNames
}

func cleanUpstreamDetail(api *provider.APIError) string {
	if api == nil {
		return ""
	}
	msg := strings.TrimSpace(api.Detail)
	if msg == "" {
		return ""
	}
	msg = leadingStatusCodePrefix.ReplaceAllString(msg, "")
	if api.Code != "" {
		prefix := api.Code + ":"
		if len(msg) >= len(prefix) && strings.EqualFold(msg[:len(prefix)], prefix) {
			msg = strings.TrimSpace(msg[len(prefix):])
		}
	}
	return strings.TrimSpace(msg)
}

func formatCardMeta(api *provider.APIError, err error, includeMessage bool) string {
	if api == nil {
		if err == nil {
			return ""
		}
		return strings.TrimSpace(provider.Explain(err))
	}
	var lines []string
	if includeMessage {
		if msg := cleanUpstreamDetail(api); msg != "" {
			lines = append(lines, msg)
		}
	}
	var tags []string
	if api.Code != "" {
		tags = append(tags, "`"+api.Code+"`")
	} else if api.Status > 0 {
		tags = append(tags, fmt.Sprintf("HTTP `%d`", api.Status))
	}
	if api.RequestID != "" {
		tags = append(tags, fmt.Sprintf("Request ID: `%s`", api.RequestID))
	}
	if len(tags) > 0 {
		lines = append(lines, strings.Join(tags, " · "))
	}
	return strings.Join(lines, "\n\n")
}
