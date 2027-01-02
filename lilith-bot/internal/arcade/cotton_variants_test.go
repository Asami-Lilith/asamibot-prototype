package arcade

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"
)

var cottonVariantBases = [...]dollSpec{
	{0, 1, 0, 0, 0, 3, 0, 0, 1, 7, 0, 0, 0, 0, 0, 0},
	{2, 5, 2, 4, 7, 9, 8, 4, 7, 7, 7, 4, 5, 4, 0, 0},
	{1, 2, 1, 3, 4, 5, 2, 3, 3, 4, 3, 2, 2, 3, 0, 0},
}

func cottonVariantFingerprint(field, option int) [sha256.Size]byte {
	h := sha256.New()
	for _, base := range cottonVariantBases {
		raw := dollRaw(base)
		raw[field] = option
		cardHash := sha256.Sum256(cottonCard(dollFromRaw(raw)))
		_, _ = h.Write(cardHash[:])
	}
	var out [sha256.Size]byte
	copy(out[:], h.Sum(nil))
	return out
}

func TestCottonVariantsAllFieldsAndOptionsDistinct(t *testing.T) {
	if len(dollOptionNames) != dollFieldCount || dollFieldCount != 15 {
		t.Fatalf("字段表数量=%d/%d，期望=15", len(dollOptionNames), dollFieldCount)
	}
	if len(cottonVariantBases) < 2 {
		t.Fatal("联合指纹至少需要两个不同基准角色")
	}

	for field := 0; field < dollFieldCount; field++ {
		options := dollOptionNames[field]
		if len(options) < 2 {
			t.Errorf("字段[%d] %s 可选项不足，索引=%v", field, dollFieldNames[field], options)
			continue
		}
		seen := make(map[[sha256.Size]byte][]int, len(options))
		for option := range options {
			fp := cottonVariantFingerprint(field, option)
			seen[fp] = append(seen[fp], option)
		}
		for _, indices := range seen {
			if len(indices) < 2 {
				continue
			}
			names := make([]string, len(indices))
			for i, index := range indices {
				names[i] = options[index]
			}
			t.Errorf("碰撞 字段[%d]=%s 选项索引=%v 名称=%v 联合渲染指纹相同",
				field, dollFieldNames[field], indices, names)
		}
	}
}

func TestCottonVariantsPresetEquipReload(t *testing.T) {
	const user = "cotton-variants-preset"
	cat := dollSpec{0, 1, 0, 0, 0, 3, 0, 0, 1, 7, 0, 0, 0, 0, 0, 0}
	cream := dollSpec{0, 0, 0, 0, 4, 3, 0, 0, 1, 6, 1, 0, 0, 0, 0, 0}
	catCard := snowCard(cat)
	creamCard := snowCard(cream)

	var state json.RawMessage
	run := func(command, args string) Result {
		t.Helper()
		res := doll(dollTestInput(state, user, command, args))
		if res.State != nil {
			raw, err := json.Marshal(res.State)
			if err != nil {
				t.Fatalf("序列化状态失败: %v", err)
			}
			state = raw
		}
		return res
	}
	expectCard := func(label string, res Result, want []byte, wantCode string) {
		t.Helper()
		if len(res.PNG) == 0 || !bytes.Equal(res.PNG, want) {
			t.Errorf("%s 未渲染预期 snowCard", label)
		}
		if !strings.Contains(res.Text, "外观码："+wantCode) {
			t.Errorf("%s 外观码缺失: %q", label, res.Text)
		}
	}

	catCode := dollEncode(cat)
	creamCode := dollEncode(cream)

	res := run("#捏人", "猫糖")
	expectCard("猫糖预设", res, catCard, catCode)
	if got := dollDraft(mustDollStore(t, state).Users[dollUserKey(user)]); got != cat {
		t.Errorf("猫糖预设草稿=%v 期望=%v", got, cat)
	}

	res = run("#捏人", "使用")
	expectCard("装备猫糖", res, catCard, catCode)
	if worn, ok := dollCurrent(state, user); !ok || worn != cat {
		t.Errorf("装备后当前装扮=%v ok=%v", worn, ok)
	}

	res = run("#捏人", "保存 2")
	expectCard("保存猫糖槽位2", res, catCard, catCode)
	res = run("#捏人", "奶樱")
	expectCard("奶樱预设", res, creamCard, creamCode)

	res = run("#角色卡", "")
	expectCard("预设不自动替换当前", res, catCard, catCode)
	if got, ok := dollCurrent(state, user); !ok || got != cat {
		t.Errorf("奶樱预设改变了当前装备=%v ok=%v", got, ok)
	}

	res = run("#捏人", "切换 2")
	expectCard("切换读档槽位2", res, catCard, catCode)
	res = run("#角色卡", "")
	expectCard("状态重载后角色卡", res, catCard, catCode)

	res = run("#捏人", "奶樱")
	expectCard("再次试穿奶樱", res, creamCard, creamCode)
	res = run("#捏人", "使用")
	expectCard("装备奶樱", res, creamCard, creamCode)
	res = run("#捏人", "保存 1")
	expectCard("保存奶樱槽位1", res, creamCard, creamCode)

	res = run("#捏人", "切换 2")
	expectCard("读档猫糖槽位2", res, catCard, catCode)
	res = run("#捏人", "切换 1")
	expectCard("读档奶樱槽位1", res, creamCard, creamCode)
}
