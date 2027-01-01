package arcade

import (
	"context"
	"encoding/json"

	"lilith-bot/internal/store"
)

const (
	harborLinkStreet = 1 << iota
	harborLinkRoam
	harborLinkTrain
)

// harborLinks inspects enabled peer modules for this bot and chat. Failed reads
// contribute no bonus, and this function never writes any module state.
func harborLinks(ctx context.Context, db *store.Store, blocked arcadeDisabledSet, in Input) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if db == nil || ctx.Err() != nil {
		return 0
	}
	load := func(moduleID string) json.RawMessage {
		if arcadeModuleBlocked(blocked, arcadeModule{ID: moduleID}) || ctx.Err() != nil {
			return nil
		}
		env, err := arcadeLoadEnvelope(ctx, db, arcadeStateKey(moduleID, in.Bot, in.Chat))
		if err != nil || len(env.State) == 0 {
			return nil
		}
		return env.State
	}

	mask := 0
	if raw := load("street"); len(raw) > 0 {
		state := streetDecode(raw)
		if len(state.Shops) > 0 {
			mask |= harborLinkStreet
		}
	}
	if raw := load("roam"); len(raw) > 0 {
		state, _ := roamLoad(raw, in.Now)
		if state.Active || len(state.Stamps) > 0 || state.Last > 0 {
			mask |= harborLinkRoam
		}
	}
	if raw := load("train"); len(raw) > 0 {
		state, _ := trainDecode(raw)
		p := state.Profile
		if state.Active != nil || p.Runs > 0 || p.Finished > 0 || p.Clears > 0 ||
			p.Best > 0 || p.DailyBest > 0 || p.DailyDone > 0 || p.Badges != 0 ||
			p.Stories != 0 || p.SeenTickets != 0 {
			mask |= harborLinkTrain
		}
	}
	return mask
}
