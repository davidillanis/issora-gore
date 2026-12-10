package model

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func fixture[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	b, e := os.ReadFile("testdata/" + name + ".json")
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	out, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	// RawMessage compares fields and exact number tokens without float64 conversion.
	var actual, expected map[string]json.RawMessage
	if e = json.Unmarshal(out, &actual); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &expected); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %s, expected %s", out, b)
	}
	return v
}
func val[T any](v T) *T { return &v }
func check(t *testing.T, got []Violation, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %+v, want fields %v", got, want)
	}
	for i, g := range got {
		if g.Field != want[i] || g.Message == "" {
			t.Fatalf("got %+v, want fields %v", got, want)
		}
	}
}
func TestJavaWalletContract(t *testing.T) {
	fixture[WalletResponse](t, "wallet")
	fixture[WalletTransactionResponse](t, "transaction")
}
func TestJavaNotificationAndDeviceContracts(t *testing.T) {
	check(t, fixture[NotificationRequest](t, "notification").Validate())
	check(t, fixture[NotificationUsersRequest](t, "recipients").Validate())
	check(t, fixture[DeviceRequest](t, "device").Validate())
	check(t, NotificationRequest{}.Validate(), "token", "token")
	check(t, NotificationUsersRequest{}.Validate())
	check(t, NotificationAnyRequest{}.Validate(), "tokens", "title", "body")
	check(t, NotificationAnyRequest{Tokens: []*string{val("token"), nil, val(" ")}, Title: val("T"), Body: val("B")}.Validate(), "tokens[1].<list element>", "tokens[2].<list element>")
	check(t, DeviceRequest{}.Validate(), "deviceId", "osType")
	for _, osType := range []OSType{Android, IOS, Web} {
		check(t, DeviceRequest{DeviceID: val("device"), OSType: val(osType)}.Validate())
	}
}
func TestJavaTransferAndAdjustmentValidation(t *testing.T) {
	check(t, fixture[WalletAdjustmentRequest](t, "adjustment").Validate())
	a := UUID("123e4567-e89b-12d3-a456-426614174000")
	b := UUID("123e4567-e89b-12d3-a456-426614174001")
	check(t, TransferRequest{Amount: val(Decimal("-1"))}.Validate(), "userSenderId", "userReceiverId", "amount")
	check(t, TransferRequest{UserSenderID: &a, UserReceiverID: &a, Amount: val(Decimal("0.1"))}.Validate(), "userReceiverId")
	check(t, TransferRequest{UserSenderID: &a, UserReceiverID: &b, Amount: val(Decimal("0.01"))}.Validate())
	check(t, WalletAdjustmentRequest{Amount: val(Decimal("-0.00e+100"))}.Validate(), "userId", "amount", "idempotencyKey")
	check(t, WalletAdjustmentRequest{UserID: &a, Amount: val(Decimal("-0.01")), IdempotencyKey: val("  ")}.Validate(), "idempotencyKey")
	check(t, WalletAdjustmentRequest{UserID: &a, Amount: val(Decimal("-2.50")), IdempotencyKey: val("key")}.Validate())
}
func TestJavaEmailDomainValidation(t *testing.T) {
	raw, err := os.ReadFile("testdata/email-domain.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		email, expected, ok := strings.Cut(row, "\t")
		if !ok || expected != "true" && expected != "false" {
			t.Fatalf("invalid email fixture %q", row)
		}
		violations := UserCreateRequest{Name: val("Test"), Email: &email}.Validate()
		if (len(violations) == 0) != (expected == "true") {
			t.Errorf("email %q: expected valid=%s, got violations %v", email, expected, violations)
		}
	}
}

func TestJavaUserValidationAndProjection(t *testing.T) {
	fixture[UserResponse](t, "user")
	check(t, UserCreateRequest{}.Validate(), "name", "email")
	check(t, UserCreateRequest{Name: val("Test"), Email: val("not-an-email")}.Validate(), "email")
	check(t, UserCreateRequest{Name: val("Test"), Email: val(" ")}.Validate(), "email", "email")
	check(t, UserCreateRequest{Name: val("Test"), Email: val(strings.Repeat("a", 65) + "@example.com")}.Validate(), "email")
	check(t, UserCreateRequest{Name: val("Test"), Email: val("name@example.com")}.Validate())
	check(t, UserCreateRequest{Name: val("Test"), Email: val(`"quoted local"@example.com`)}.Validate())
	check(t, UserUpdateRequest{}.Validate())
	u := User{UserResponse: UserResponse{Name: val("Test"), DNI: val("synthetic"), Enabled: true}, Applications: []*Application{{Role: val("admin")}}}
	if got := fmt.Sprint(u); got != "UserPort{id=null, enabled=true}" {
		t.Errorf("unexpected operational representation: %s", got)
	}
	projected := u.ToUserResponseProjection()
	raw, e := json.Marshal(projected)
	if e != nil {
		t.Fatal(e)
	}
	s := string(raw)
	if strings.Contains(s, "applications") || strings.Contains(s, "admin") || strings.Contains(s, `"role"`) || !strings.Contains(s, `"dni":"synthetic"`) || !strings.Contains(s, `"createdAt":null`) {
		t.Fatal(s)
	}
	if partial := projected.ToPartialUser(); partial.Applications != nil || !reflect.DeepEqual(partial.UserResponse, u.UserResponse) {
		t.Fatalf("invalid partial projection")
	}
	u.Applications = []*Application{}
	if u.ToUserResponseProjection().ToPartialUser().Applications != nil {
		t.Fatal("reconstructed user has known applications")
	}
}

func TestUserProjectionsOwnTheirFields(t *testing.T) {
	user := User{UserResponse: fixture[UserResponse](t, "user")}
	projection := user.ToUserResponseProjection()
	partial := projection.ToPartialUser()
	*projection.Name = "projection"
	*partial.Email = "partial@example.com"

	if *user.Name != "Fixture" || *user.Email != "user@example.com" {
		t.Error("changing a projection changed the original user")
	}
	if *partial.Name != "Fixture" || *projection.Email != "user@example.com" {
		t.Error("changing one projection changed the other")
	}
}

func TestApplicationSetWireContract(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`null`, `null`},
		{`[]`, `[]`},
		{`["a","a",null,null,""]`, `["a",null,""]`},
	} {
		var input UserCreateRequest
		if err := json.Unmarshal([]byte(`{"application":`+tc.input+`,"unknown":1}`), &input); err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(input.Application)
		if err != nil || string(out) != tc.want {
			t.Errorf("application %s: got %s (%v), want %s", tc.input, out, err, tc.want)
		}
	}
}
func TestScalarWireSafety(t *testing.T) {
	for _, s := range []string{`"12.50"`, "01", "NaN"} {
		var v Decimal
		if json.Unmarshal([]byte(s), &v) == nil {
			t.Fatalf("accepted %s", s)
		}
	}
	d := Decimal("9007199254740993.50")
	b, e := json.Marshal(d)
	if e != nil || string(b) != string(d) {
		t.Fatalf("%s: %v", b, e)
	}
	var local LocalDateTime
	if json.Unmarshal([]byte(`"2026-12-01T10:15:00Z"`), &local) == nil {
		t.Fatal("accepted timezone")
	}
	normalized, err := json.Marshal(LocalDateTime("2026-12-01T10:15:00.120"))
	if err != nil || string(normalized) != `"2026-12-01T10:15:00.12"` {
		t.Fatalf("unexpected local timestamp: %s (%v)", normalized, err)
	}

	var os OSType
	if json.Unmarshal([]byte(`"WINDOWS"`), &os) == nil {
		t.Fatal("accepted unsupported OS")
	}
	var id UUID
	if json.Unmarshal([]byte(`"not-a-uuid"`), &id) == nil {
		t.Fatal("accepted malformed UUID")
	}
}

func TestDecimalScale(t *testing.T) {
	raw, err := os.ReadFile("testdata/decimal-scale.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		input, scale, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("invalid decimal fixture: %q", line)
		}
		t.Run(input, func(t *testing.T) {
			wantValid := scale != "invalid"
			var decoded Decimal
			if err := json.Unmarshal([]byte(input), &decoded); (err == nil) != wantValid {
				t.Errorf("decode %s: %v", input, err)
			}
			encoded, err := json.Marshal(Decimal(input))
			if (err == nil) != wantValid || wantValid && string(encoded) != input {
				t.Errorf("encode %s: %s, %v", input, encoded, err)
			}
			if sign, err := Decimal(input).Sign(); (err == nil) != wantValid || wantValid && sign != 1 {
				t.Errorf("sign of %s: %d, %v", input, sign, err)
			}
		})
	}
}

func TestScalarErrorAndBoundaryPaths(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		dst  any
	}{
		{"set", `"not a set"`, new(StringSet)},
		{"UUID type", `42`, new(UUID)},
		{"UUID malformed", `"invalid"`, new(UUID)},
		{"OS type", `42`, new(OSType)},
		{"OS unsupported", `"OTHER"`, new(OSType)},
		{"date type", `42`, new(LocalDate)},
		{"date invalid", `"2026-02-30"`, new(LocalDate)},
		{"datetime type", `42`, new(LocalDateTime)},
		{"datetime invalid", `"2026-02-30T12:00:00"`, new(LocalDateTime)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := json.Unmarshal([]byte(tc.raw), tc.dst); err == nil {
				t.Errorf("accepted %s", tc.raw)
			}
		})
	}
	for _, input := range []any{
		UUID("invalid"), OSType("OTHER"), LocalDate("invalid"), LocalDateTime("invalid"),
	} {
		if _, err := json.Marshal(input); err == nil {
			t.Errorf("encoded invalid value %v", input)
		}
	}
	var date LocalDate
	if err := json.Unmarshal([]byte(`"2026-12-01"`), &date); err != nil || date != "2026-12-01" {
		t.Errorf("date = %s (%v)", date, err)
	}
	var timestamp LocalDateTime
	if err := json.Unmarshal([]byte(`"2026-12-01T10:15"`), &timestamp); err != nil || timestamp != "2026-12-01T10:15:00" {
		t.Errorf("timestamp = %s (%v)", timestamp, err)
	}
	for _, v := range []any{UUID("123e4567-e89b-12d3-a456-426614174000"), IOS, date, timestamp} {
		if _, err := json.Marshal(v); err != nil {
			t.Errorf("could not encode %v: %v", v, err)
		}
	}
	for _, input := range []string{"bad", "2026-02-30T12:00:00", "2026-01-01T25:00:00"} {
		if _, err := canonicalTime(input); err == nil {
			t.Errorf("accepted local time %q", input)
		}
	}
	if got := fmt.Sprint(User{UserResponse: UserResponse{ID: val(UUID("123e4567-e89b-12d3-a456-426614174000"))}}); !strings.Contains(got, "123e4567-e89b-12d3-a456-426614174000") {
		t.Errorf("representation = %q", got)
	}
}

func TestValidationBoundaryPaths(t *testing.T) {
	a := UUID("123e4567-e89b-12d3-a456-426614174000")
	b := UUID("123e4567-e89b-12d3-a456-426614174001")
	check(t, TransferRequest{UserSenderID: &a, UserReceiverID: &b}.Validate(), "amount")
	check(t, TransferRequest{UserSenderID: &a, UserReceiverID: &b, Amount: val(Decimal("invalid"))}.Validate(), "amount")
	check(t, WalletAdjustmentRequest{UserID: &a, Amount: val(Decimal("invalid")), IdempotencyKey: val("key")}.Validate(), "amount")
	check(t, WalletAdjustmentRequest{UserID: &a, IdempotencyKey: val("key")}.Validate(), "amount")
	check(t, UserPersonCreateRequest{}.Validate())
	// Domain literals are validated by net/mail, unlike named DNS labels.
	if !validEmailDomain("[127.0.0.1]") {
		t.Error("address literal was rejected")
	}
	// An ASCII domain can contain individually valid labels and still exceed 255 bytes.
	if validEmailDomain(strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 63) + ".com") {
		t.Error("accepted an oversized ASCII domain")
	}
	if validEmail("plainaddress") {
		t.Error("accepted an address without @")
	}
	if !validEmail(`"quoted local"@example.com`) {
		t.Error("rejected quoted local part")
	}
	for _, input := range []string{"invalid@@example.com", "Display <a@example.com>", " a@example.com"} {
		if validEmail(input) {
			t.Errorf("accepted non-address %q", input)
		}
	}
	if blank(val("word")) || blank(val("\u00a0")) || !blank(val(" ")) {
		t.Error("incorrect whitespace classification")
	}
}
