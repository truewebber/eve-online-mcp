package eve

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

var (
	tagRe = regexp.MustCompile(`<[^>]+>`)
	brRe  = regexp.MustCompile(`(?i)<br\s*/?>`)
)

type SocialNotificationsIn struct {
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type FittingListIn struct {
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

func eveSocialNotifications(ctx context.Context, a *actor, in SocialNotificationsIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	token, err := a.scopedCharacter(ctx, "esi-characters.read_notifications.v1", "notifications")
	if err != nil {
		return nil, wrap("eveSocialNotifications", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "notifications"), &cid, nil, nil)
	if err != nil {
		return nil, wrap("eveSocialNotifications", err)
	}
	notes := j.Maps(result.Data)
	if len(notes) == 0 {
		return map[string]any{fCharacter: token.CharacterName, "notifications": []any{}, fDataAge: result.StaleNote()}, nil
	}
	senders := make([]int, 0, len(notes))
	for _, n := range notes {
		senders = append(senders, j.Int(n["sender_id"]))
	}
	names, err := a.Resolver.Names(ctx, senders, nil)
	if err != nil {
		return nil, wrap("eveSocialNotifications", err)
	}
	sort.Slice(notes, func(i, k int) bool { return j.Str(notes[i][fTimestamp]) > j.Str(notes[k][fTimestamp]) })
	rows := make([]map[string]any, 0, len(notes))
	unread := 0
	for _, n := range notes {
		if !j.Bool(n["is_read"]) {
			unread++
		}
		rows = append(rows, notificationRow(n, names))
	}
	paged := applyLimit(rows, limitOr(in.Limit, limitDefault), "")

	return merge(map[string]any{
		fCharacter: token.CharacterName, fUnread: unread, fDataAge: result.StaleNote(),
		"notifications": project(paged.Rows, []string{fType, fFrom, fTimestamp, fRead}, concise(in.ResponseFormat)),
	}, paged.fields), nil
}

func notificationRow(n map[string]any, names map[int]string) map[string]any {
	from := names[j.Int(n["sender_id"])]
	if from == "" {
		from = j.Str(n["sender_type"])
	}
	detail := strings.ReplaceAll(j.Str(n["text"]), "\n", " ")
	if len(detail) > textPreview {
		detail = detail[:textPreview]
	}
	var det any
	if detail != "" {
		det = detail
	}

	return map[string]any{
		fType: n[fType], fFrom: from, fTimestamp: n[fTimestamp],
		fRead: j.Bool(n["is_read"]), "detail": det,
	}
}

func eveFittingList(ctx context.Context, a *actor, in FittingListIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	token, err := a.scopedCharacter(ctx, "esi-fittings.read_fittings.v1", fFittings)
	if err != nil {
		return nil, wrap("eveFittingList", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), fFittings), &cid, nil, nil)
	if err != nil {
		return nil, wrap("eveFittingList", err)
	}
	fittings := j.Maps(result.Data)
	if len(fittings) == 0 {
		return map[string]any{fCharacter: token.CharacterName, fFittings: []any{}, fNote: "None saved.", fDataAge: result.StaleNote()}, nil
	}
	idSet := map[int]struct{}{}
	for _, f := range fittings {
		idSet[j.Int(f[fShipTypeID])] = struct{}{}
		for _, i := range j.Maps(f[fItems]) {
			idSet[j.Int(i[fTypeID])] = struct{}{}
		}
	}
	names, err := a.Resolver.Names(ctx, setToList(idSet), nil)
	if err != nil {
		return nil, wrap("eveFittingList", err)
	}
	rows := make([]map[string]any, 0, len(fittings))
	for _, f := range fittings {
		rows = append(rows, fittingRow(f, names))
	}
	paged := applyLimit(rows, limitOr(in.Limit, limitShort), "")

	return merge(map[string]any{
		fCharacter: token.CharacterName, fDataAge: result.StaleNote(),
		fFittings: project(paged.Rows, []string{fFittingID, fName, fShip, "module_count"}, concise(in.ResponseFormat)),
	}, paged.fields), nil
}

func fittingRow(f map[string]any, names map[int]string) map[string]any {
	items := j.Maps(f[fItems])
	mods := make([]string, 0, len(items))
	for _, i := range items {
		mods = append(mods, fmt.Sprintf("%v x%v [%v]", nameOr(names, j.Int(i[fTypeID])), i[fQuantity], i["flag"]))
	}
	desc := j.Str(f[fDescription])
	if len(desc) > fittingDescPreview {
		desc = desc[:fittingDescPreview]
	}
	var d any
	if desc != "" {
		d = desc
	}

	return map[string]any{
		fFittingID: f[fFittingID], fName: f[fName], fShip: names[j.Int(f[fShipTypeID])],
		"module_count": len(j.Slice(f[fItems])), fDescription: d, fModules: mods,
	}
}

func stripMarkup(body string) string {
	return strings.TrimSpace(tagRe.ReplaceAllString(brRe.ReplaceAllString(body, "\n"), ""))
}
