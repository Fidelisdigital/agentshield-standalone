package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	"github.com/canopy-network/go-plugin/contract"
	shieldcrypto "github.com/canopy-network/go-plugin/crypto"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

func main() {
	owner, _ := hex.DecodeString("1111111111111111111111111111111111111111")
	agent, _ := hex.DecodeString("2222222222222222222222222222222222222222")
	recipient, _ := hex.DecodeString("3333333333333333333333333333333333333333")

	fixtures := []struct {
		name string
		msg  proto.Message
	}{
		{"deposit", &contract.MessageDeposit{
			OwnerAddress: owner, Amount: 123456,
		}},
		{"set_allowance", &contract.MessageSetAllowance{
			OwnerAddress: owner, AgentAddress: agent,
			MaxPerTx: 500, WindowCap: 5000,
			WindowBlocks: 100, ExpiryHeight: 9000,
		}},
		{"agent_spend", &contract.MessageAgentSpend{
			AgentAddress: agent, OwnerAddress: owner,
			ToAddress: recipient, Amount: 250,
		}},
		{"revoke_allowance", &contract.MessageRevokeAllowance{
			OwnerAddress: owner, AgentAddress: agent,
		}},
		{"withdraw", &contract.MessageWithdraw{
			OwnerAddress: owner, Amount: 750,
		}},
	}

	output := make(map[string]string)

	for _, fixture := range fixtures {
		anyMessage, err := anypb.New(fixture.msg)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		signBytes, err := shieldcrypto.GetSignBytes(
			fixture.name,
			anyMessage,
			1700000000,
			1234,
			10000,
			"phase13-parity",
			1,
			7,
		)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		output[fixture.name] = hex.EncodeToString(signBytes)
	}

	encoder := json.NewEncoder(os.Stdout)
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
