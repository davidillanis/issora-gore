package model

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDTOExchange(t *testing.T) {
	export, verify := os.Getenv("ISSORA_DTO_GO"), os.Getenv("ISSORA_DTO_JAVA")
	if export == "" && verify == "" {
		t.Skip("run consumer-smoke/verify.sh for Java DTO exchange")
	}
	checkDTOExchange[WalletResponse](t, "wallet", export, verify)
	checkDTOExchange[WalletTransactionResponse](t, "transaction", export, verify)
	for _, name := range []string{"recipients", "recipients-empty", "recipients-null"} {
		checkDTOExchange[NotificationUsersRequest](t, name, export, verify)
	}
}

func checkDTOExchange[T any](t *testing.T, name, export, verify string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		want := fixture[T](t, name)
		file := name + ".json"
		expected, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if export != "" {
			if err := os.WriteFile(filepath.Join(export, file), expected, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if verify != "" {
			raw, err := os.ReadFile(filepath.Join(verify, file))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(dtoJSON(t, raw), dtoJSON(t, expected)) {
				t.Fatalf("Java JSON differs from Go for %s: got %s, want %s", file, raw, expected)
			}
			var got T
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Java DTO differs from %s: %s", file, raw)
			}
		}
	})
}

func dtoJSON(t *testing.T, raw []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}
