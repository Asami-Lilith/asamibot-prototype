package arcade

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

func nightCardFixture() nightState {
	return nightState{
		Phase:   nightPhaseDone,
		Host:    "private-host-id",
		Seed:    0x123456789abcdef0,
		Act:     nightActs - 1,
		Score:   6,
		StartAt: 1770000000000000000,
		LastAt:  1770000000000000000,
		EndedAt: 1770000000000000000,
		Members: []nightMember{
			{User: "secret-user-1", Role: "灯师"},
			{User: "secret-user-2", Role: "潜客"},
			{User: "secret-user-3", Role: "信使"},
			{User: "secret-user-4", Role: "灯师"},
			{User: "secret-user-5", Role: "潜客"},
			{User: "secret-user-6", Role: "信使"},
		},
	}
}

func nightCardBounds(t *testing.T, data []byte) (int, int) {
	t.Helper()
	if len(data) == 0 {
		t.Fatal("night card returned empty PNG")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode night card PNG: %v", err)
	}
	b := img.Bounds()
	return b.Dx(), b.Dy()
}

func TestNightCardDeterministicDimensionsAndPrivacy(t *testing.T) {
	st := nightCardFixture()
	data := nightCard(st)
	w, h := nightCardBounds(t, data)
	if w != nightCardW*nightCardScale || h != nightCardH*nightCardScale {
		t.Fatalf("night card size = %dx%d, want %dx%d", w, h, nightCardW*nightCardScale, nightCardH*nightCardScale)
	}
	if len(data) > 320<<10 || len(data) > arcadeMaxPNGSize {
		t.Fatalf("night card PNG too large: %d bytes", len(data))
	}
	if !bytes.Equal(data, nightCard(st)) {
		t.Fatal("night card is not deterministic for the same state")
	}

	renamed := st
	renamed.Host = "other-private-host"
	renamed.Members = append([]nightMember(nil), st.Members...)
	for i := range renamed.Members {
		renamed.Members[i].User = "different-private-user-" + string(rune('A'+i))
	}
	if !bytes.Equal(data, nightCard(renamed)) {
		t.Fatal("night card depends on private user or host IDs")
	}
	for _, private := range []string{"secret-user-", "private-host-id"} {
		if bytes.Contains(data, []byte(private)) {
			t.Fatalf("night card bytes leak %q", private)
		}
	}

	varied := st
	varied.Seed ^= 0x55aa55aa55aa55aa
	if bytes.Equal(data, nightCard(varied)) {
		t.Fatal("seed/weather changes did not change the night card")
	}
	roleChanged := st
	roleChanged.Members = append([]nightMember(nil), st.Members...)
	roleChanged.Members[0].Role = "信使"
	if bytes.Equal(data, nightCard(roleChanged)) {
		t.Fatal("role changes did not change the night card")
	}
	progressChanged := st
	progressChanged.Phase = nightPhasePlay
	progressChanged.Act = 1
	progressChanged.Score = 2
	if bytes.Equal(data, nightCard(progressChanged)) {
		t.Fatal("progress changes did not change the night card")
	}

	for n := nightMinPlayers; n <= nightMaxPlayers; n++ {
		crew := st
		crew.Members = append([]nightMember(nil), st.Members[:n]...)
		crewData := nightCard(crew)
		cw, ch := nightCardBounds(t, crewData)
		if cw != nightCardW*nightCardScale || ch != nightCardH*nightCardScale ||
			len(crewData) > 320<<10 {
			t.Fatalf("%d crew card = %dx%d, %d bytes", n, cw, ch, len(crewData))
		}
	}
}

func TestNightCardWritesSample(t *testing.T) {
	data := nightCard(nightCardFixture())
	nightCardBounds(t, data)
	const samplePath = "/tmp/night-card.png"
	if err := os.WriteFile(samplePath, data, 0o644); err != nil {
		t.Fatalf("write sample %s: %v", samplePath, err)
	}
	if info, err := os.Stat(samplePath); err != nil || info.Size() != int64(len(data)) {
		t.Fatalf("sample stat = %+v err=%v, want %d bytes", info, err, len(data))
	}
}
