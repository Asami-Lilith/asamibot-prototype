package arcade

import (
	"context"

	"lilith-bot/internal/store"
)

func dollModuleOpen(blocked arcadeDisabledSet) bool {
	for _, mod := range arcadeModules {
		if mod.ID == "doll" {
			return !arcadeModuleBlocked(blocked, mod)
		}
	}
	return false
}

// dollResolveInput reads the caller's worn doll in this bot and chat only.
// A disabled doll module leaves the code empty so caller cards keep defaults.
func dollResolveInput(ctx context.Context, db *store.Store, blocked arcadeDisabledSet, in Input) Input {
	in.DollCode = ""
	in.DollOn = dollModuleOpen(blocked)
	if !in.DollOn || db == nil {
		return in
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return in
	}
	env, err := arcadeLoadEnvelope(ctx, db, arcadeStateKey("doll", in.Bot, in.Chat))
	if err != nil || len(env.State) == 0 {
		return in
	}
	if d, ok := dollCurrent(env.State, in.User); ok {
		in.DollCode = dollEncode(d)
	}
	return in
}

func dollSnapshot(in Input) string {
	if !in.DollOn || in.DollCode == "" {
		return ""
	}
	d, ok := dollDecode(in.DollCode)
	if !ok {
		return ""
	}
	return dollEncode(d)
}

// harborDollBlit fits the transparent snow sprite into an existing card
// rectangle using nearest-neighbor sampling so every source pixel stays crisp.
func harborDollBlit(c *harborCanvas, code string, x, y, w, h int) bool {
	if c == nil || code == "" || w <= 0 || h <= 0 {
		return false
	}
	d, ok := dollDecode(code)
	if !ok {
		return false
	}
	sp := snowSprite(d, "")
	if sp == nil || sp.Bounds().Dx() <= 0 || sp.Bounds().Dy() <= 0 {
		return false
	}
	for dy := 0; dy < h; dy++ {
		sy := dy * sp.Bounds().Dy() / h
		for dx := 0; dx < w; dx++ {
			sx := dx * sp.Bounds().Dx() / w
			co := sp.RGBAAt(sx, sy)
			if co.A == 0 {
				continue
			}
			c.set(x+dx, y+dy, co)
		}
	}
	return true
}
