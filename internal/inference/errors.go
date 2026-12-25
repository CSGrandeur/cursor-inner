package inference

import (
	"errors"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"cursor-inner/internal/config"
	"cursor-inner/internal/i18n"
	"cursor-inner/internal/protox"
	"cursor-inner/internal/provider"
)

// Cursor 3.26.13 cursor-agent-host 如何处理 invocation_end.error（见 docs/local-loop-protocol.md「错误」）：
// RunInferenceInvocationError{code, message, details[{type, value}]} 被还原成 ConnectError，
// details 里 type 为 "aiserver.v1.ErrorDetails" 的一条决定分类：
//   - ErrorDetails.error = CUSTOM_MESSAGE(29) 且 details.is_retryable != true → NonRetriableError，
//     界面显示 details.title / details.detail，回合停止；
//   - 没有 ErrorDetails 时一律当 RetriableError，界面显示 "Reconnecting..." 并重开 RunInference 重试。
//
// 不用 BAD_API_KEY / NOT_LOGGED_IN 之类：那些会弹 Cursor 自己的“配置/登录/升级”动作，不适合自定义模型。
const (
	errorDetailsType   = "aiserver.v1.ErrorDetails"
	errCustomMessage   = 29
	codeFailedPrecond  = 9
	codeUnavailable    = 14
	maxTransientRounds = 2 // 同一对话连续几次临时失败交给 Cursor 重试；再失败就停下说明原因
)

// failure 是一次模型调用失败给 Cursor 的答复。
type failure struct {
	code      int
	message   string
	title     string
	detail    string
	buttons   []protox.ErrorButton
	retryable bool // true：不带 ErrorDetails，让 Cursor 自己重试
}

type errorOpts struct {
	settingsURL string
	group       *config.Group
}

func (r *Runs) errorCardOpts(m config.Model) errorOpts {
	var o errorOpts
	if r.SettingsURL != nil {
		o.settingsURL = r.SettingsURL()
	}
	if r.GroupLookup != nil && m.GroupID != "" {
		if g, ok := r.GroupLookup(m.GroupID); ok {
			o.group = &g
		}
	}
	return o
}

func quotaExhausted(api *provider.APIError) bool {
	return provider.IsQuotaExhausted(api)
}

// classify 把模型错误分成“停下并说明”和“让 Cursor 重试”。transientSoFar 是本对话此前连续临时失败的次数。
func classify(err error, model string, transientSoFar int) failure {
	return classifyWithOpts(err, model, transientSoFar, errorOpts{})
}

func classifyWithOpts(err error, model string, transientSoFar int, opts errorOpts) failure {
	why := provider.Explain(err)
	var api *provider.APIError
	isAPI := errors.As(err, &api)
	modelsLink := ""
	if base := strings.TrimRight(strings.TrimSpace(opts.settingsURL), "/"); base != "" {
		modelsLink = base + "/#models"
	}
	stop := func(title, hint i18n.Text, btns ...protox.ErrorButton) failure {
		detail := hint.String()
		if why != "" {
			detail += "\n\n" + i18n.Tf("模型返回：%s", "Model said: %s", why).String()
		}
		return failure{code: codeFailedPrecond, message: why, title: title.String(), detail: detail, buttons: btns}
	}
	switch {
	case isAPI && quotaExhausted(api):
		// 上游常把欠费/月度配额耗尽报成 401/403/429，不沿用“429 限流”措辞。
		resetAt, resetRaw, hasReset := provider.ParseResetTime(api.Detail+" "+api.Text, time.Now(), time.Local)
		var hint i18n.Text
		if hasReset {
			hint = i18n.Tf(
				"当前接口的套餐或账户额度已用完，预计 **%s**（本地时间）重置（原值 `%s`）。请到模型配置页切换套餐，或换一个模型继续。",
				"The balance or quota for this model is exhausted. Expected reset: **%s** local time (`%s`). Switch plans in Model Settings or pick another model.",
				resetAt.Format("2006-01-02 15:04"), resetRaw,
			)
		} else {
			hint = i18n.T(
				"这个模型的账户余额或额度不足。请到模型配置页切换套餐、到服务商处充值，或换一个模型后重试。",
				"The account for this model has no balance or quota left. Switch plans in Model Settings, top up with the provider, or pick another model.",
			)
		}
		if api.Detail != "" {
			why = api.Detail
		}
		var btns []protox.ErrorButton
		if modelsLink != "" {
			btns = append(btns, protox.ErrorButton{Label: i18n.T("打开模型配置", "Model Settings").String(), URL: modelsLink})
		}
		btns = append(btns, protox.ErrorButton{Label: i18n.T("切换至 Auto", "Switch to Auto").String(), SwitchModel: "default"})
		return stop(i18n.Tf("自定义模型 %s 额度用完了", "Custom model %s is out of quota", model), hint, btns...)
	case isAPI && api.Kind == provider.KindAuth:
		var btns []protox.ErrorButton
		if modelsLink != "" {
			btns = append(btns, protox.ErrorButton{Label: i18n.T("打开模型配置", "Model Settings").String(), URL: modelsLink})
		}
		return stop(i18n.Tf("自定义模型 %s 的密钥被拒绝", "Custom model %s rejected the API key", model),
			i18n.T("请在 cursor-inner 设置页检查这个模型的 API Key 和接口地址，然后重试。", "Check this model's API key and base URL in cursor-inner settings, then retry."), btns...)
	case isAPI && api.Kind == provider.KindContextOverflow:
		return stop(i18n.Tf("对话太长，%s 放不下", "This chat is too long for %s", model),
			i18n.T("请开一个新对话，或换一个上下文更大的模型。", "Start a new chat or switch to a model with a larger context window."),
			protox.ErrorButton{Label: i18n.T("切换至 Auto", "Switch to Auto").String(), SwitchModel: "default"})
	case isAPI && api.Kind == provider.KindBadRequest:
		var btns []protox.ErrorButton
		if modelsLink != "" {
			btns = append(btns, protox.ErrorButton{Label: i18n.T("打开模型配置", "Model Settings").String(), URL: modelsLink})
		}
		return stop(i18n.Tf("自定义模型 %s 拒绝了这次请求", "Custom model %s rejected the request", model),
			i18n.T("模型服务商认为请求不合法，重试也会一样。请检查 cursor-inner 里这个模型的设置，或换一个模型。", "The provider rejected this request as invalid, so retrying will not help. Check this model's settings in cursor-inner or pick another model."), btns...)
	case provider.Retryable(err) || (!isAPI && isTransport(err)):
		if transientSoFar < maxTransientRounds {
			return failure{code: codeUnavailable, message: why, retryable: true}
		}
		return stop(i18n.Tf("暂时连不上自定义模型 %s", "Can't reach custom model %s right now", model),
			i18n.T("已经重试多次仍然失败。请检查网络、代理和模型服务状态，稍后点重试。", "Several retries failed. Check the network, proxy and the provider's status, then retry later."))
	default:
		return stop(i18n.Tf("自定义模型 %s 调用失败", "Custom model %s failed", model),
			i18n.T("请检查 cursor-inner 里这个模型的设置后重试。", "Check this model's settings in cursor-inner, then retry."))
	}
}

func isTransport(err error) bool {
	t := strings.ToLower(err.Error())
	for _, k := range []string{"connection refused", "connection reset", "no such host", "timeout", "eof", "broken pipe"} {
		if strings.Contains(t, k) {
			return true
		}
	}
	return false
}

// endFor 编码 invocation_end：可重试时只带 code/message；要停下时附 ErrorDetails{CUSTOM_MESSAGE, {title, detail, is_retryable=false, ...}}。
func endFor(id string, f failure) []byte {
	b := appendStr(nil, 1, id)
	e := appendInt(nil, 1, f.code)
	e = appendStr(e, 2, f.message)
	if !f.retryable {
		ed := protox.EncodeErrorDetails(protox.ErrorCard{
			Title:               f.title,
			Detail:              f.detail,
			IsRetryable:         false,
			ShowRequestID:       false,
			ShouldShowImmediate: true,
			AdditionalInfo:      map[string]string{"hideKeybindings": "true"},
			Buttons:             f.buttons,
		})
		d := appendStr(nil, 1, errorDetailsType)
		d = appendBytes(d, 2, ed)
		e = appendBytes(e, 3, d)
	}
	b = appendBytes(b, 2, e)
	return msg(4, b)
}

func appendBytes(b []byte, num int, v []byte) []byte {
	b = protowire.AppendTag(b, protowire.Number(num), protowire.BytesType)
	return protowire.AppendBytes(b, v)
}
