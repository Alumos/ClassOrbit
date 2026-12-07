package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// dmMembers builds the canonical member list + key for two fixture students.
func dmPair(t *testing.T, f chatFixture, a, b int) (string, []chatSender, chatSender, chatSender) {
	t.Helper()
	sa := chatSender{"student", fmt.Sprint(f.students[a].ID), f.students[a].Name}
	sb := chatSender{"student", fmt.Sprint(f.students[b].ID), f.students[b].Name}
	key := dmKeyFor(f.attendance.ID, chatDMParticipant(sa), chatDMParticipant(sb))
	return key, []chatSender{sa, sb}, sa, sb
}

func dmEpoch(t *testing.T, h *chatHub, key string) string {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	room := h.dms[key]
	if room == nil {
		t.Fatalf("dm room %s not created", key)
	}
	return room.epoch
}

func drainDM(c *chatClient) {
	for {
		select {
		case <-c.events:
		default:
			return
		}
	}
}

func postDM(t *testing.T, f chatFixture, cookie *http.Cookie, peer, epoch, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	payload, _ := json.Marshal(chatMessageInput{Text: body, ClientMessageID: key, Epoch: epoch})
	return chatRequestTest(t, f, "POST", "/api/public/chat/dm/"+peer+"/messages", string(payload), cookie)
}

func TestChatDMPeersAndIsolation(t *testing.T) {
	f := newChatFixture(t)
	cookieA := signChatStudent(t, f, 0, nil)
	cookieB := signChatStudent(t, f, 1, nil)
	_ = signChatStudent(t, f, 2, nil)

	// Peer list: teacher + the two other present classmates, never self.
	peersResp := chatRequestTest(t, f, "GET", "/api/public/chat/dm/peers", "", cookieA)
	if peersResp.Code != 200 {
		t.Fatal(peersResp.Code, peersResp.Body.String())
	}
	var peers []chatPeer
	if err := json.Unmarshal(peersResp.Body.Bytes(), &peers); err != nil {
		t.Fatal(err)
	}
	if len(peers) != 3 {
		t.Fatalf("expected teacher + 2 classmates, got %d: %s", len(peers), peersResp.Body.String())
	}
	if peers[0].Peer != "teacher" || peers[0].Role != "teacher" {
		t.Fatalf("teacher must lead the peer list: %+v", peers[0])
	}
	selfID := fmt.Sprint(f.students[0].ID)
	for _, p := range peers {
		if p.ID == selfID && p.Role == "student" {
			t.Fatal("self appeared in peer list")
		}
	}

	// B opens the A↔B room; A sends; B receives; C must not.
	key, members, sa, sb := dmPair(t, f, 0, 1)
	clientB, err := f.server.chat.subscribeDM(key, f.attendance.ID, members, sb, hashSessionToken(cookieB.Value), false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	drainDM(clientB)
	epoch := dmEpoch(t, f.server.chat, key)

	keyC, membersC, _, sc := dmPair(t, f, 0, 2)
	clientC, err := f.server.chat.subscribeDM(keyC, f.attendance.ID, membersC, sc, "hashC", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	drainDM(clientC)

	sent := postDM(t, f, cookieA, fmt.Sprint(f.students[1].ID), epoch, "dm-aaaaaaaaaaaaaa", "悄悄话")
	if sent.Code != 201 {
		t.Fatal(sent.Code, sent.Body.String())
	}
	select {
	case event := <-clientB.events:
		if !strings.Contains(string(event.wire), "悄悄话") || !strings.Contains(string(event.wire), "event: message") {
			t.Fatalf("B got wrong event: %s", event.wire)
		}
	case <-time.After(time.Second):
		t.Fatal("B did not receive the direct message")
	}
	select {
	case <-clientC.events:
		t.Fatal("direct message leaked to another conversation")
	default:
	}

	// Retry with the same key is idempotent; different text conflicts.
	retry := postDM(t, f, cookieA, fmt.Sprint(f.students[1].ID), epoch, "dm-aaaaaaaaaaaaaa", "悄悄话")
	if retry.Code != 200 || retry.Body.String() != sent.Body.String() {
		t.Fatal("retry duplicated", retry.Code)
	}
	if conflict := postDM(t, f, cookieA, fmt.Sprint(f.students[1].ID), epoch, "dm-aaaaaaaaaaaaaa", "改口"); conflict.Code != 409 {
		t.Fatal("conflict not detected", conflict.Code)
	}
	// Self and unknown peers are rejected.
	if self := postDM(t, f, cookieA, selfID, epoch, "dm-bbbbbbbbbbbbbb", "自己"); self.Code != 422 {
		t.Fatal("self dm accepted", self.Code)
	}
	if stale := postDM(t, f, cookieA, fmt.Sprint(f.students[1].ID), "wrong-epoch", "dm-cccccccccccccc", "旧"); stale.Code != 409 {
		t.Fatal("stale epoch accepted", stale.Code)
	}
	_ = sa
}

func TestChatDMTeacherVisibilityAndControl(t *testing.T) {
	f := newChatFixture(t)
	cookieA := signChatStudent(t, f, 0, nil)
	_ = signChatStudent(t, f, 1, nil)
	key, members, sa, sb := dmPair(t, f, 0, 1)
	clientB, _ := f.server.chat.subscribeDM(key, f.attendance.ID, members, sb, "hashB", false, time.Now())
	drainDM(clientB)
	epoch := dmEpoch(t, f.server.chat, key)
	if sent := postDM(t, f, cookieA, fmt.Sprint(f.students[1].ID), epoch, "dm-aaaaaaaaaaaaaa", "你好"); sent.Code != 201 {
		t.Fatal(sent.Code, sent.Body.String())
	}

	// Teacher sees the conversation and may watch it (observe) without membership.
	list := chatRequestTest(t, f, "GET", fmt.Sprintf("/api/chat/rooms/%d/dm", f.attendance.ID), "", f.teacher)
	if list.Code != 200 {
		t.Fatal(list.Code, list.Body.String())
	}
	var convs []chatDMConversation
	json.Unmarshal(list.Body.Bytes(), &convs)
	if len(convs) != 1 || convs[0].Key != key || convs[0].MessageCount != 1 {
		t.Fatalf("teacher conversation list wrong: %s", list.Body.String())
	}
	teacherSender := chatSender{"teacher", "1", "teacher"}
	observer, err := f.server.chat.subscribeDM(key, f.attendance.ID, members, teacherSender, hashSessionToken(f.teacher.Value), true, time.Now())
	if err != nil {
		t.Fatal("teacher observe rejected", err)
	}
	drainDM(observer)

	// Teacher cannot speak in a student↔student room.
	payload, _ := json.Marshal(chatMessageInput{Text: "老师插话", ClientMessageID: "dm-teacher00000001", Epoch: epoch})
	forbidden := chatRequestTest(t, f, "POST", fmt.Sprintf("/api/chat/rooms/%d/dm/%s/messages", f.attendance.ID, key), string(payload), f.teacher)
	if forbidden.Code != 403 {
		t.Fatal("teacher spoke into student dm", forbidden.Code, forbidden.Body.String())
	}

	// Teacher↔student is a real conversation the teacher can send into.
	tKey := dmKeyFor(f.attendance.ID, chatDMParticipant(sa), "t1")
	tMembers := []chatSender{sa, teacherSender}
	clientT, _ := f.server.chat.subscribeDM(tKey, f.attendance.ID, tMembers, teacherSender, hashSessionToken(f.teacher.Value), false, time.Now())
	drainDM(clientT)
	tEpoch := dmEpoch(t, f.server.chat, tKey)
	tPayload, _ := json.Marshal(chatMessageInput{Text: "老师回复", ClientMessageID: "dm-teacher00000002", Epoch: tEpoch})
	tSend := chatRequestTest(t, f, "POST", fmt.Sprintf("/api/chat/rooms/%d/dm/%s/messages", f.attendance.ID, tKey), string(tPayload), f.teacher)
	if tSend.Code != 201 {
		t.Fatal("teacher dm send failed", tSend.Code, tSend.Body.String())
	}

	// Clearing a student conversation is audited and rotates the epoch.
	clear := chatRequestTest(t, f, "DELETE", fmt.Sprintf("/api/chat/rooms/%d/dm/%s/messages", f.attendance.ID, key), "", f.teacher)
	if clear.Code != 200 {
		t.Fatal(clear.Code, clear.Body.String())
	}
	if count, ok := f.server.chat.dmStats(key); !ok || count != 0 {
		t.Fatal("clear did not empty the dm room", count, ok)
	}
	var audited int
	f.server.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action='chat.dm_clear'`).Scan(&audited)
	if audited != 1 {
		t.Fatal("dm clear not audited", audited)
	}
	// Malformed / cross-session keys are rejected.
	if bad := chatRequestTest(t, f, "DELETE", fmt.Sprintf("/api/chat/rooms/%d/dm/%s/messages", f.attendance.ID, "not-a-key"), "", f.teacher); bad.Code != 422 {
		t.Fatal("bad key accepted", bad.Code)
	}
	if missing := chatRequestTest(t, f, "DELETE", fmt.Sprintf("/api/chat/rooms/%d/dm/%s/messages", f.attendance.ID, dmKeyFor(f.attendance.ID, "s999", "s888")), "", f.teacher); missing.Code != 404 {
		t.Fatal("missing dm room not 404", missing.Code)
	}
}

func TestChatDMPauseMirrorsGroup(t *testing.T) {
	f := newChatFixture(t)
	cookieA := signChatStudent(t, f, 0, nil)
	_ = signChatStudent(t, f, 1, nil)
	key, members, _, sb := dmPair(t, f, 0, 1)
	clientB, _ := f.server.chat.subscribeDM(key, f.attendance.ID, members, sb, "hashB", false, time.Now())
	drainDM(clientB)
	epoch := dmEpoch(t, f.server.chat, key)

	pause := chatRequestTest(t, f, "PATCH", fmt.Sprintf("/api/chat/rooms/%d", f.attendance.ID), `{"paused":true}`, f.teacher)
	if pause.Code != 200 {
		t.Fatal(pause.Code)
	}
	if blocked := postDM(t, f, cookieA, fmt.Sprint(f.students[1].ID), epoch, "dm-pause000000001", "暂停时"); blocked.Code != 409 {
		t.Fatal("student dm not paused with group", blocked.Code, blocked.Body.String())
	}
	// Teacher↔student stays open while the group is paused.
	teacherSender := chatSender{"teacher", "1", "teacher"}
	sa := chatSender{"student", fmt.Sprint(f.students[0].ID), f.students[0].Name}
	tKey := dmKeyFor(f.attendance.ID, chatDMParticipant(sa), "t1")
	clientT, _ := f.server.chat.subscribeDM(tKey, f.attendance.ID, []chatSender{sa, teacherSender}, teacherSender, hashSessionToken(f.teacher.Value), false, time.Now())
	drainDM(clientT)
	tEpoch := dmEpoch(t, f.server.chat, tKey)
	payload, _ := json.Marshal(chatMessageInput{Text: "老师仍可私聊", ClientMessageID: "dm-pause000000002", Epoch: tEpoch})
	if ok := chatRequestTest(t, f, "POST", fmt.Sprintf("/api/chat/rooms/%d/dm/%s/messages", f.attendance.ID, tKey), string(payload), f.teacher); ok.Code != 201 {
		t.Fatal("teacher dm blocked by group pause", ok.Code, ok.Body.String())
	}
}

func TestChatDMRevocationAndBounds(t *testing.T) {
	f := newChatFixture(t)
	cookieA := signChatStudent(t, f, 0, nil)
	cookieB := signChatStudent(t, f, 1, nil)
	key, members, sa, sb := dmPair(t, f, 0, 1)
	clientA, err := f.server.chat.subscribeDM(key, f.attendance.ID, members, sa, hashSessionToken(cookieA.Value), false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	drainDM(clientA)
	epoch := dmEpoch(t, f.server.chat, key)
	if sent := postDM(t, f, cookieA, fmt.Sprint(f.students[1].ID), epoch, "dm-revoke00000001", "在吗"); sent.Code != 201 {
		t.Fatal(sent.Code)
	}
	// Marking A absent revokes the credential and drops the DM stream.
	absent := chatRequestTest(t, f, "PATCH", fmt.Sprintf("/api/attendance/%d/records/%d", f.attendance.ID, f.students[0].ID), `{"status":"absent"}`, f.teacher)
	if absent.Code != 200 {
		t.Fatal(absent.Code, absent.Body.String())
	}
	select {
	case <-clientA.done:
	case <-time.After(time.Second):
		t.Fatal("revoked student kept the dm stream")
	}
	if got := chatRequestTest(t, f, "GET", "/api/public/chat/dm/peers", "", cookieA); got.Code != 401 {
		t.Fatal("revoked identity still lists peers", got.Code)
	}
	_ = cookieB
	_ = sb

	// Bounded rooms and history (isolated hub).
	h := newChatHub()
	defer h.reset(true)
	now := time.Now()
	for i := 0; i < chatMaxDMRooms; i++ {
		k := dmKeyFor(1, fmt.Sprintf("s%d", i), "t1")
		if _, err := h.subscribeDM(k, 1, []chatSender{{"student", fmt.Sprint(i), "x"}, {"teacher", "1", "t"}}, chatSender{"student", fmt.Sprint(i), "x"}, fmt.Sprintf("h%d", i), false, now); err != nil {
			t.Fatal(err)
		}
	}
	overKey := dmKeyFor(1, "s9999", "t1")
	if _, err := h.subscribeDM(overKey, 1, []chatSender{{"student", "9999", "x"}, {"teacher", "1", "t"}}, chatSender{"student", "9999", "x"}, "h9999", false, now); err == nil {
		t.Fatal("unbounded dm rooms")
	}
	// History cap per room on a second fresh hub so the room budget is free.
	h2 := newChatHub()
	defer h2.reset(true)
	bk := dmKeyFor(2, "s1", "s2")
	bm := []chatSender{{"student", "1", "a"}, {"student", "2", "b"}}
	bc, err := h2.subscribeDM(bk, 2, bm, chatSender{"student", "1", "a"}, "hb", false, now)
	if err != nil {
		t.Fatal(err)
	}
	drainDM(bc)
	be := dmEpoch(t, h2, bk)
	for i := 0; i < chatDMMaxMessages+50; i++ {
		if _, _, err := h2.sendDM(bk, 2, bm, chatSender{"student", "1", "a"}, chatMessageInput{Text: strings.Repeat("字", 200), ClientMessageID: fmt.Sprintf("dm-bound-%012d", i), Epoch: be}, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	h2.mu.Lock()
	room := h2.dms[bk]
	if len(room.messages) > chatDMMaxMessages || room.bytes > chatDMMaxBytes {
		t.Fatal("dm history exceeded bounds")
	}
	h2.mu.Unlock()
}
