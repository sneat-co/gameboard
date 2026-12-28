// Copyright 2026 Sneat.app

package gameboard

import (
	"maps"
	"regexp"
	"unicode/utf8"
)

var codeGameID = regexp.MustCompile("^HX-[0-9a-f]{32}$")

type pilotRecord struct {
	Revision  int64  `firestore:"revision"`
	Pending   string `firestore:"pending"`
	SKU       string `firestore:"sku"`
	Accepted  int64  `firestore:"accepted"`
	Consent   string `firestore:"consent"`
	Code      string `firestore:"code"`
	Member    string `firestore:"member"`
	MemberSKU string `firestore:"memberSKU"`
	CreateKey string `firestore:"createKey"`
	GameID    string `firestore:"gameID"`
	LobbyCode string `firestore:"lobbyCode"`
	Lobby     string `firestore:"lobby"`
}

var pilotKey = regexp.MustCompile(`^[1-9][0-9]{12}:[0-9a-f]{64}$`)

func memberSKU(s string) bool { return s == "hextlers-monthly" || s == "hextlers-yearly" }

func (s pilotRecord) valid() bool {
	if s.Revision < 0 {
		return false
	}
	if s.Pending == "" {
		if s.SKU != "" || s.Consent != "" || s.Accepted != 0 || s.Code != "" {
			return false
		}
	} else if !hostingName.MatchString(s.Pending) || !hostingName.MatchString(s.Consent) ||
		!codeGameID.MatchString(s.Code) || s.Accepted <= 0 || s.Accepted > 253402300799 ||
		(!memberSKU(s.SKU) && s.SKU != "hextlers-game-2" && s.SKU != "hextlers-game-3" && s.SKU != "hextlers-game-4") {
		return false
	}
	if s.Member == "" {
		if s.MemberSKU != "" {
			return false
		}
	} else if !memberSKU(s.MemberSKU) || !codeGameID.MatchString(s.Member) || memberSKU(s.SKU) || s.Code == s.Member {
		return false
	}
	if s.CreateKey == "" {
		return s.Lobby == "" && s.GameID == "" && s.LobbyCode == ""
	}
	return pilotKey.MatchString(s.CreateKey) && s.Lobby != "" && len(s.Lobby) <= 16*1024 && utf8.ValidString(s.Lobby) &&
		(s.LobbyCode == "" || codeGameID.MatchString(s.LobbyCode)) && (s.GameID == "" || hexDigest.MatchString(s.GameID))
}

func (s pilotRecord) fields(uid, space string) map[string]any {
	return map[string]any{
		"kind": "hextlers-hosted-test", "scope": "prod", "appUserID": uid, "spaceID": space,
		"revision": s.Revision, "pending": s.Pending, "sku": s.SKU, "accepted": s.Accepted, "consent": s.Consent,
		"code": s.Code, "member": s.Member, "memberSKU": s.MemberSKU, "gameID": s.GameID,
		"createKey": s.CreateKey, "lobbyCode": s.LobbyCode, "lobby": s.Lobby,
	}
}

// readPilotRecord accepts only an exact, bound hosted TEST product. The common
// product reader removes the separately validated complimentary fields first.
func readPilotRecord(fields map[string]any, uid, space string) (pilotRecord, error) {
	var s pilotRecord
	s.Revision, _ = fields["revision"].(int64)
	s.Pending, _ = fields["pending"].(string)
	s.SKU, _ = fields["sku"].(string)
	s.Accepted, _ = fields["accepted"].(int64)
	s.Consent, _ = fields["consent"].(string)
	s.Code, _ = fields["code"].(string)
	s.Member, _ = fields["member"].(string)
	s.MemberSKU, _ = fields["memberSKU"].(string)
	s.CreateKey, _ = fields["createKey"].(string)
	s.GameID, _ = fields["gameID"].(string)
	s.LobbyCode, _ = fields["lobbyCode"].(string)
	s.Lobby, _ = fields["lobby"].(string)
	if s.Revision <= 0 || !s.valid() || !maps.Equal(s.fields(uid, space), fields) {
		return pilotRecord{}, ErrHostingConflict
	}
	return s, nil
}
