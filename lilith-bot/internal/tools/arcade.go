package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
)

const (
	arcadeQueryMaxBytes = 2048
	arcadeReadOnlyNote  = "（只读查询，不会代玩家操作或修改游戏进度。）"
	arcadeNoImageNote   = "（只读查询只返回文字，未发送程序图；需要把图发到当前会话，请调用 qq_arcade_image。）"
	arcadeImageSentNote = "程序图已发送到当前会话；仅出图，不会代玩家操作或修改游戏进度。"
	arcadeHarborDenied  = "雾港只读查询仅支持无参数、档案、教学、地图、身份卡、回顾、帮助，以及别名 #身份卡、#雾港地图、#继续。\n下一步：写入指令由玩家在正式会话亲自发送，模型不代操作。"
	arcadeNightDenied   = "雾港夜班只读查询仅支持 #跑团 无参、#团况、#跑团 状态、#跑团 教学、#跑团 帮助、#跑团 战报。\n下一步：开团 灯师|潜客|信使、加入 灯师|潜客|信使、出发、1/2、助阵、催场、离队、收团由玩家在正式会话亲自发送，模型不代操作。"
)

const (
	arcadeCoachTrain       = "若有当前取舍，以沉稳检票员口吻点明一处和可选编号，不预言结果。"
	arcadeCoachStage       = "若有当前幕，以制片人口吻借小道具给一句灵感，不预言结局。"
	arcadeCoachRoam        = "只像邮差转述已有路线、时长和归航事实，不添画外音。"
	arcadeCoachVault       = "只给排除法和线索收窄的推理方法，不猜具体密码。"
	arcadeCoachStreet      = "以街区导览口吻短答，只说现有店位、晨光和空位。"
	arcadeCoachSky         = "只读结果未发图，以观景口吻按文字描述星象、地貌和天气。"
	arcadeCoachMeet        = "按当前时段交集作实用短答，保留可选编号，不替玩家拍板。"
	arcadeCoachPantry      = "按现有食材、口味和时限作实用短答，保留菜谱事实。"
	arcadeCoachHarbor      = "以雾港灯师口吻分步陪玩：先读这一幕和两条选项，保留1/2、消耗收益风险，只提示不代选。"
	arcadeCoachHarborTeach = "以雾港灯师口吻按无参、教学、入港、启程、选1或2、扎营返航分步讲解，示例写真实指令。"
	arcadeCoachHarborCard  = "以雾港信使口吻只述卡面与地图图例，不补未出现设定，不替玩家选择或行动。"
	arcadeCoachNight       = "以雾港夜班GM口吻只读群内团况，按四幕局势带氛围并复盘已有信息，提示成员亲自发令，禁止代操作、编造结算或替玩家选1/2。"
	arcadeCoachNightTeach  = "以雾港夜班GM口吻识别新手想玩时教真实指令：#跑团 开团 灯师|潜客|信使、#跑团 加入 灯师|潜客|信使、#跑团 出发、#跑团 1或2、#跑团 助阵、#跑团 催场、#跑团 离队、#跑团 收团、#跑团 战报、#团况；写指令由群成员亲自发送。"
	arcadeCoachNightHelp   = "以雾港夜班GM口吻说明 #团况 读当前团况，#跑团 教学 学真实指令，#跑团 战报 只读复盘，所有写操作由玩家亲自发送。"
	arcadeCoachNightReport = "以雾港夜班GM口吻只读复盘战报，按已有四幕、分工与风险讲述经过，不修改结算，不虚构未出现的信息。"
)

func decodeArcadeArgs(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		trimmed = []byte("{}")
	}
	if trimmed[0] != '{' {
		return errors.New("参数必须是 JSON 对象")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("参数不合法或包含不支持的字段: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("参数只能包含一个 JSON 对象")
	}
	return nil
}

type arcadeTarget struct {
	Trigger    *model.Inbound
	TurnKey    string
	TriggerKey string
	MsgID      string
}

func resolveArcadeTarget(env *Env) (arcadeTarget, error) {
	if env == nil {
		return arcadeTarget{}, errors.New("缺少当前会话")
	}
	if b := env.Arcade; b != nil {
		if b.Ambient {
			return arcadeTarget{}, errors.New("插话消息不能使用游乐场工具")
		}
		if b.Trigger == nil {
			return arcadeTarget{}, errors.New("缺少当前触发消息")
		}
		turnKey := b.TurnKey
		if turnKey == "" {
			turnKey = env.TurnKey
		}
		if turnKey == "" {
			turnKey = b.TriggerKey
		}
		triggerKey := b.TriggerKey
		if triggerKey == "" {
			triggerKey = b.Trigger.DedupKey
		}
		msgID := b.MsgID
		if msgID == "" {
			msgID = b.Trigger.MessageID
		}
		return arcadeTarget{Trigger: b.Trigger, TurnKey: turnKey, TriggerKey: triggerKey, MsgID: msgID}, nil
	}
	if env.Trigger == nil {
		return arcadeTarget{}, errors.New("缺少当前触发消息")
	}
	if env.Trigger.Ambient {
		return arcadeTarget{}, errors.New("插话消息不能使用游乐场工具")
	}
	turnKey := env.TurnKey
	if turnKey == "" {
		turnKey = env.TriggerKey
	}
	return arcadeTarget{Trigger: env.Trigger, TurnKey: turnKey, TriggerKey: env.TriggerKey, MsgID: env.MsgID}, nil
}

func arcadeToolAllowed(env *Env, needSender bool) (arcadeTarget, error) {
	target, err := resolveArcadeTarget(env)
	if err != nil {
		return arcadeTarget{}, err
	}
	if env.BotID == "" || env.Conv.ID == "" || target.Trigger.AuthorID == "" {
		return arcadeTarget{}, errors.New("缺少当前会话或玩家信息")
	}
	if needSender && env.Sender == nil {
		return arcadeTarget{}, errors.New("当前会话没有可用的发送器")
	}
	if env.Services == nil {
		return arcadeTarget{}, errors.New("游乐场配置不可用")
	}
	cfg := env.Services.Config
	if !cfg.Commands.Enabled {
		return arcadeTarget{}, errors.New("游乐场命令未启用")
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Mode), "observe") {
		return arcadeTarget{}, errors.New("observe 模式下不能使用游乐场工具")
	}
	return target, nil
}

func validArcadeQuery(raw string) (string, error) {
	query := strings.TrimSpace(raw)
	if query == "" {
		return "", errors.New("query 不能为空")
	}
	if len(query) > arcadeQueryMaxBytes {
		return "", errors.New("query 太长")
	}
	if !strings.HasPrefix(query, "#") {
		return "", errors.New("query 必须是 # 开头的玩家指令")
	}
	for _, r := range query {
		if unicode.IsControl(r) {
			return "", errors.New("query 不能包含换行或控制字符")
		}
	}
	return query, nil
}

func arcadeQueryParts(query string) (command, args string) {
	rest := strings.TrimPrefix(strings.TrimSpace(query), "#")
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", ""
	}
	return fields[0], strings.Join(fields[1:], " ")
}

func arcadeHarborCommand(command string) bool {
	switch command {
	case "雾港", "雾港地图", "身份卡", "继续":
		return true
	default:
		return false
	}
}

func arcadeHarborQuery(query string) bool {
	command, _ := arcadeQueryParts(query)
	return arcadeHarborCommand(command)
}

func arcadeNightQuery(query string) bool {
	command, _ := arcadeQueryParts(query)
	return command == "跑团" || command == "团况"
}

func arcadeHarborReadOnly(query string) bool {
	command, args := arcadeQueryParts(query)
	if !arcadeHarborCommand(command) {
		return false
	}
	switch command {
	case "雾港地图", "身份卡", "继续":
		return args == ""
	case "雾港":
		switch args {
		case "", "档案", "教学", "地图", "身份卡", "回顾", "帮助":
			return true
		}
	}
	return false
}

func arcadeNightReadOnly(query string) bool {
	command, args := arcadeQueryParts(query)
	switch command {
	case "团况":
		return args == ""
	case "跑团":
		switch args {
		case "", "状态", "教学", "帮助", "战报":
			return true
		}
	}
	return false
}

func arcadeHarborImageAllowed(query string) bool {
	command, args := arcadeQueryParts(query)
	switch command {
	case "身份卡", "雾港地图":
		return args == ""
	case "雾港":
		return args == "地图" || args == "身份卡"
	default:
		return false
	}
}

func validArcadeImageQuery(raw string) (string, error) {
	query, err := validArcadeQuery(raw)
	if err != nil {
		return "", err
	}
	rest := strings.TrimPrefix(query, "#")
	cut := strings.IndexFunc(rest, unicode.IsSpace)
	command, args := rest, ""
	if cut >= 0 {
		command = rest[:cut]
		args = strings.TrimSpace(rest[cut:])
	}
	switch command {
	case "街景", "鱼缸":
		if args != "" {
			return "", fmt.Errorf("#%s 不接受参数", command)
		}
	case "星图", "像素岛":
		if strings.Contains(args, "#") {
			return "", errors.New("一次只能请求一张程序图")
		}
	case "雾港", "雾港地图", "身份卡":
		if !arcadeHarborImageAllowed(query) {
			return "", errors.New("雾港图片只允许 #身份卡、#雾港 身份卡、#雾港地图 或 #雾港 地图")
		}
	default:
		return "", errors.New("只允许 #街景、#鱼缸、#星图 [短语]、#像素岛 [短语] 或雾港图片 #身份卡、#雾港地图")
	}
	return query, nil
}

func callArcadePreview(ctx context.Context, env *Env, target arcadeTarget, query string) (arcade.Result, error) {
	return arcade.PreviewWithKey(ctx, env.Store, append([]string(nil), env.Services.Config.Commands.ArcadeDisabled...),
		env.BotID, env.Conv.Key(), target.Trigger.AuthorID, target.TurnKey, query, time.Now())
}

func arcadeReadOnlyText(res arcade.Result) string {
	text := strings.TrimSpace(res.Text)
	if len(res.PNG) > 0 {
		text = strings.ReplaceAll(text, "以下仅为演示出图", "以下仅为演示文字，未发送图片")
		lines := strings.Split(text, "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.Contains(line, "画好了") || strings.Contains(line, "图像已生成") {
				continue
			}
			kept = append(kept, line)
		}
		text = strings.TrimSpace(strings.Join(kept, "\n"))
		if text == "" {
			text = "本次只读查询没有可转述的文字结果。"
		}
		return text + "\n" + arcadeNoImageNote
	}
	if text == "" {
		return "没有查到可用的只读信息。"
	}
	return text
}

func arcadeCoachNote(query string, res arcade.Result) string {
	text := strings.TrimSpace(res.Text)
	if strings.Contains(text, "写操作不会执行") ||
		strings.Contains(text, "暂未开放") ||
		strings.Contains(text, "暂停开放") {
		return ""
	}
	fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(query), "#"))
	if len(fields) == 0 {
		return ""
	}
	command := fields[0]
	guide := ""
	switch command {
	case "末班车":
		if len(fields) == 1 || (len(fields) == 2 && (fields[1] == "状态" || fields[1] == "status")) {
			guide = arcadeCoachTrain
		} else if len(fields) >= 2 && fields[1] == "试跑" && !strings.Contains(text, "试跑只接受") {
			guide = arcadeCoachTrain
		}
	case "剧场":
		guide = arcadeCoachStage
	case "猫旅":
		guide = arcadeCoachRoam
	case "破译":
		guide = arcadeCoachVault
	case "造街":
		guide = arcadeCoachStreet
	case "星图", "像素岛":
		if len(res.PNG) > 0 {
			guide = arcadeCoachSky
		}
	case "凑局":
		guide = arcadeCoachMeet
	case "冰箱":
		guide = arcadeCoachPantry
	case "雾港":
		if len(fields) == 1 {
			guide = arcadeCoachHarbor
		} else if len(fields) == 2 {
			switch fields[1] {
			case "教学":
				guide = arcadeCoachHarborTeach
			case "地图", "身份卡":
				guide = arcadeCoachHarborCard
			case "档案", "回顾", "帮助":
				guide = arcadeCoachHarbor
			}
		}
	case "雾港地图", "身份卡":
		if len(fields) == 1 {
			guide = arcadeCoachHarborCard
		}
	case "继续":
		if len(fields) == 1 {
			guide = arcadeCoachHarbor
		}
	case "跑团":
		if len(fields) == 1 {
			guide = arcadeCoachNightHelp
		} else if len(fields) == 2 {
			switch fields[1] {
			case "状态":
				guide = arcadeCoachNight
			case "教学":
				guide = arcadeCoachNightTeach
			case "帮助":
				guide = arcadeCoachNightHelp
			case "战报":
				guide = arcadeCoachNightReport
			}
		}
	case "团况":
		if len(fields) == 1 {
			guide = arcadeCoachNight
		}
	}
	if guide == "" {
		return ""
	}
	return "内部引导：" + guide
}

func toolArcade(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Query string `json:"query"`
	}
	if err := decodeArcadeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	target, err := arcadeToolAllowed(env, false)
	if err != nil {
		return Result{}, err
	}
	query, err := validArcadeQuery(a.Query)
	if err != nil {
		return Result{}, err
	}
	if arcadeHarborQuery(query) && !arcadeHarborReadOnly(query) {
		return Result{Text: arcadeHarborDenied + "\n" + arcadeReadOnlyNote}, nil
	}
	if arcadeNightQuery(query) && !arcadeNightReadOnly(query) {
		return Result{Text: arcadeNightDenied + "\n" + arcadeReadOnlyNote}, nil
	}
	res, err := callArcadePreview(ctx, env, target, query)
	if err != nil {
		return Result{}, err
	}
	text := arcadeReadOnlyText(res)
	if coach := arcadeCoachNote(query, res); coach != "" {
		text += "\n" + coach
	}
	return Result{Text: text + "\n" + arcadeReadOnlyNote}, nil
}

func toolArcadeImage(ctx context.Context, env *Env, raw json.RawMessage) (Result, error) {
	var a struct {
		Query string `json:"query"`
		Final bool   `json:"final"`
	}
	if err := decodeArcadeArgs(raw, &a); err != nil {
		return Result{}, err
	}
	target, err := arcadeToolAllowed(env, true)
	if err != nil {
		return Result{}, err
	}
	query, err := validArcadeImageQuery(a.Query)
	if err != nil {
		return Result{}, err
	}
	res, err := callArcadePreview(ctx, env, target, query)
	if err != nil {
		return Result{}, err
	}
	if mime, _ := detectImage(res.PNG); mime != "image/png" {
		reason := strings.TrimSpace(res.Text)
		if reason == "" {
			reason = "程序没有生成有效 PNG"
		}
		return Result{}, fmt.Errorf("未发送图片：%s", reason)
	}
	sum, err := env.Sender.Send(ctx, env.Conv, outbound.Payload{
		TurnKey:          target.TurnKey,
		TriggerKey:       target.TriggerKey,
		MsgID:            target.MsgID,
		Final:            a.Final,
		PassiveOnly:      true,
		ImageData:        res.PNG,
		ImageName:        "arcade.png",
		ImageContentType: "image/png",
	})
	if err != nil {
		return Result{}, err
	}
	text := arcadeImageSentNote
	if a.Final {
		text = "程序图已发送到当前会话并结束回合；仅出图，不会代玩家操作或修改游戏进度。"
	}
	if previewText := strings.TrimSpace(res.Text); previewText != "" {
		text = previewText + "\n" + text
	}
	return Result{Text: text, Sent: sum.Sent+sum.Duplicates > 0, EndTurn: a.Final}, nil
}
