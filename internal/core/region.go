package core

import (
	"slices"
	"strings"
)

// Region recognizes provider labels, never changing the name used by Mihomo.
func Region(name string) string {
	var first rune
	for _, r := range name {
		if r >= '🇦' && r <= '🇿' {
			if first != 0 {
				return string([]rune{first, 'A' + r - '🇦'})
			}
			first = 'A' + r - '🇦'
		} else {
			first = 0
		}
	}
	upper := strings.ToUpper(name)
	for _, entry := range regions {
		for _, alias := range entry.names {
			if strings.Contains(upper, alias) {
				return entry.code
			}
		}
	}
	// Match ASCII words (including US01), not fragments such as US in RUSSIA.
	for _, word := range strings.FieldsFunc(upper, func(r rune) bool { return r < 'A' || r > 'Z' }) {
		for _, entry := range regions {
			if word == entry.code || slices.Contains(entry.words, word) {
				return entry.code
			}
		}
	}
	return ""
}

var regions = []struct {
	code         string
	names, words []string
}{
	{"HK", []string{"香港", "HONG KONG"}, []string{"HONGKONG"}},
	{"TW", []string{"台湾", "台灣", "臺灣", "台北", "臺北"}, []string{"TAIWAN", "TAIPEI"}},
	{"MO", []string{"澳门", "澳門"}, []string{"MACAU", "MACAO"}},
	{"US", []string{"美国", "美國", "洛杉矶", "洛杉磯", "西雅图", "纽约", "凤凰城", "UNITED STATES", "LOS ANGELES", "NEW YORK"}, []string{"USA", "SEATTLE", "PHOENIX"}},
	{"JP", []string{"日本", "东京", "東京", "大阪"}, []string{"JAPAN", "TOKYO", "OSAKA"}},
	{"SG", []string{"新加坡", "狮城", "獅城"}, []string{"SINGAPORE"}},
	{"KR", []string{"韩国", "韓國", "首尔", "首爾", "SOUTH KOREA"}, []string{"KOREA", "SEOUL"}},
	{"GB", []string{"英国", "英國", "伦敦", "UNITED KINGDOM"}, []string{"UK", "BRITAIN", "LONDON"}},
	{"CA", []string{"加拿大"}, []string{"CANADA"}},
	{"AU", []string{"澳大利亚", "澳大利亞", "澳洲"}, []string{"AUSTRALIA"}},
	{"DE", []string{"德国", "德國"}, []string{"GERMANY"}},
	{"FR", []string{"法国", "法國"}, []string{"FRANCE"}},
	{"NL", []string{"荷兰", "荷蘭"}, []string{"NETHERLANDS"}},
	{"RU", []string{"俄罗斯", "俄羅斯"}, []string{"RUSSIA"}},
	{"ID", []string{"印尼", "印度尼西亚", "印度尼西亞"}, []string{"INDONESIA"}},
	{"IN", []string{"印度"}, []string{"INDIA"}},
	{"TH", []string{"泰国", "泰國"}, []string{"THAILAND"}},
	{"MY", []string{"马来西亚", "馬來西亞"}, []string{"MALAYSIA"}},
	{"VN", []string{"越南"}, []string{"VIETNAM"}},
	{"PH", []string{"菲律宾", "菲律賓"}, []string{"PHILIPPINES"}},
	{"TR", []string{"土耳其"}, []string{"TURKEY"}},
	{"BR", []string{"巴西"}, []string{"BRAZIL"}},
	{"CN", []string{"中国", "中國"}, []string{"CHINA"}},
}

// Candidates keeps node numbering independent of region and latency.
func Candidates(all []string, region string) []string {
	var nodes []string
	for _, n := range all {
		if n != "" && !IsBuiltin(n) && (region == "" || Region(n) == region) {
			nodes = append(nodes, n)
		}
	}
	slices.Sort(nodes)
	return slices.Compact(nodes)
}
