package i18n

type Compact struct {
	RequestMore, ResponseMore, BodyType, Failed string
}

var compactZh = Compact{
	RequestMore: "更多请求页签", ResponseMore: "更多响应页签", BodyType: "正文类型：%s", Failed: "%d 项失败",
}

var compactEn = Compact{
	RequestMore: "More request tabs", ResponseMore: "More response tabs", BodyType: "Body type: %s", Failed: "%d failed",
}

func (s *Strings) Compact() Compact {
	if s.Lang == En {
		return compactEn
	}
	return compactZh
}
