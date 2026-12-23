package i18n

type ResponseDiagnostics struct {
	Canceled, Timeout, Unauthorized, NoContent, TransportFailure          string
	AssertionFailures, SuccessfulWithFailures, ViewTests, ViewFailedTests string
	ViewAuth, ViewTimeout, ViewTrace, ViewHeaders, TLSHint                string
}

func ResponseDiagnosticsFor(lang Lang) ResponseDiagnostics {
	if lang == En {
		return ResponseDiagnostics{
			Canceled:               "Stopped waiting for this request.",
			Timeout:                "The request timed out. The server may still have processed it.",
			Unauthorized:           "The server returned 401. Check the current authentication.",
			NoContent:              "Request succeeded. There is no response body.",
			TransportFailure:       "The request failed before a response was received.",
			AssertionFailures:      "%d assertion(s) failed",
			SuccessfulWithFailures: "Request succeeded. %d assertion(s) failed.",
			ViewTests:              "View tests",
			ViewFailedTests:        "View tests (%d failed)",
			ViewAuth:               "View authentication",
			ViewTimeout:            "Open request timeout settings",
			ViewTrace:              "View request trace",
			ViewHeaders:            "View response headers",
			TLSHint:                "Review the server certificate and the trusted CA settings.",
		}
	}
	return ResponseDiagnostics{
		Canceled:               "已取消本次等待。",
		Timeout:                "等待超时，尚未确认服务端处理结果。",
		Unauthorized:           "服务端返回 401，请检查当前认证。",
		NoContent:              "请求成功，无响应正文。",
		TransportFailure:       "请求失败，未收到响应。",
		AssertionFailures:      "%d 项断言未通过",
		SuccessfulWithFailures: "请求成功，%d 项断言未通过。",
		ViewTests:              "查看测试",
		ViewFailedTests:        "查看测试（%d 项未通过）",
		ViewAuth:               "查看认证来源",
		ViewTimeout:            "打开请求超时设置",
		ViewTrace:              "查看请求链路",
		ViewHeaders:            "查看响应头",
		TLSHint:                "请检查服务端证书与受信任的 CA 设置。",
	}
}
