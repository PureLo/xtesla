package store

import "testing"

func TestDeriveCityName(t *testing.T) {
	tests := []struct {
		name        string
		province    string
		fallback    string
		displayName string
		want        string
	}{
		{
			name:        "prefecture city",
			province:    "四川省",
			fallback:    "双流区",
			displayName: "银泰城, 天府四街, 武侯区, 成都市, 四川省, 610093, 中国",
			want:        "成都市",
		},
		{
			name:        "autonomous prefecture",
			province:    "四川省",
			fallback:    "理县",
			displayName: "理县毕棚沟停车区, 朴头镇, 理县, 阿坝藏族羌族自治州, 四川省, 623100, 中国",
			want:        "阿坝藏族羌族自治州",
		},
		{
			name:        "municipality",
			province:    "重庆市",
			fallback:    "两江新区",
			displayName: "洋河北路, 观音桥街道, 两江新区, 重庆市, 400021, 中国",
			want:        "重庆市",
		},
		{
			name:        "fallback",
			province:    "四川省",
			fallback:    "未知城市",
			displayName: "",
			want:        "未知城市",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := deriveCityName(test.province, test.fallback, test.displayName)
			if got != test.want {
				t.Fatalf("deriveCityName() = %q, want %q", got, test.want)
			}
		})
	}
}
