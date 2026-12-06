package connectors

import "testing"

func TestViewerParsers(t *testing.T) {
	if n, live, err := parseTwitchViewers([]byte(`{"data":{"user":{"stream":{"viewersCount":1234}}}}`)); n != 1234 || !live || err != nil {
		t.Fatal("twitch live", n, live, err)
	}
	if _, live, _ := parseTwitchViewers([]byte(`{"data":{"user":{"stream":null}}}`)); live {
		t.Fatal("twitch offline")
	}
	if n, live, _ := parseKickViewers([]byte(`{"livestream":{"is_live":true,"viewer_count":77}}`)); n != 77 || !live {
		t.Fatal("kick live")
	}
	if _, live, _ := parseKickViewers([]byte(`{"livestream":null}`)); live {
		t.Fatal("kick offline")
	}
	yt := `{"actions":[{"updateViewershipAction":{"viewCount":{"videoViewCountRenderer":{"isLive":true,"originalViewCount":"6724"}}}}]}`
	if n, live, _ := parseYTViewers([]byte(yt)); n != 6724 || !live {
		t.Fatal("youtube live", n, live)
	}
	vod := `{"actions":[{"updateViewershipAction":{"viewCount":{"videoViewCountRenderer":{"originalViewCount":"651847123"}}}}]}`
	if _, live, _ := parseYTViewers([]byte(vod)); live {
		t.Fatal("youtube total views shouldn't count as watching")
	}
	if n := rumbleViewers([]byte(`{"livestreams":[{"is_live":true,"watching_now":42}]}`)); n != 42 {
		t.Fatal("rumble", n)
	}
	if n := rumbleViewers([]byte(`{"livestreams":[{"is_live":false,"watching_now":3}]}`)); n != -1 {
		t.Fatal("rumble offline", n)
	}
}
