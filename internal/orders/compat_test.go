package orders

import (
	"bytes"
	"testing"
)

func TestPreserveUnknownDetails(t *testing.T) {
	b, err := mergeDetails(`{"future":{"id":9007199254740993},"contract_no":"a"}`, Details{ContractNo: "b"})
	if err != nil || !bytes.Contains(b, []byte(`"future":{"id":9007199254740993}`)) || !bytes.Contains(b, []byte(`"contract_no":"b"`)) {
		t.Fatal(string(b), err)
	}
}
