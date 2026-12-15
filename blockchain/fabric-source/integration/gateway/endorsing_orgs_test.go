/*
Copyright IBM Corp All Rights Reserved.

SPDX-License-Identifier: Apache-2.0
*/

package gateway

import (
	"context"

	"github.com/golang/protobuf/proto"
	"github.com/hyperledger/fabric-protos-go/gateway"
	"github.com/hyperledger/fabric-protos-go/peer"
	"github.com/hyperledger/fabric/integration/nwo"
	"github.com/hyperledger/fabric/protoutil"
	. "github.com/onsi/gomega"
)

func submitCheckEndorsingOrgsTransaction(ctx context.Context, client gateway.GatewayClient, signingIdentity *nwo.SigningIdentity, mspids ...string) {
	transientData := make(map[string][]byte)
	for _, m := range mspids {
		transientData[m] = []byte(`true`)
	}

	proposedTransaction, transactionID := NewProposedTransaction(signingIdentity, "testchannel", "pvtmarblescc", "checkEndorsingOrg", transientData)

	endorseRequest := &gateway.EndorseRequest{
		TransactionId:          transactionID,
		ChannelId:              "testchannel",
		ProposedTransaction:    proposedTransaction,
		EndorsingOrganizations: mspids,
	}

	endorseResponse, err := client.Endorse(ctx, endorseRequest)
	Expect(err).NotTo(HaveOccurred())

	chaincodeAction, err := protoutil.GetActionFromEnvelopeMsg(endorseResponse.GetPreparedTransaction())
	Expect(err).NotTo(HaveOccurred())

	result := chaincodeAction.GetResponse()

	expectedPayload := "Peer mspid OK"
	Expect(string(result.Payload)).To(Equal(expectedPayload))
	expectedResult := &peer.Response{
		Status:  200,
		Message: "",
		Payload: []uint8(expectedPayload),
	}
	Expect(proto.Equal(result, expectedResult)).To(BeTrue(), "Expected\n\t%#v\nto proto.Equal\n\t%#v", result, expectedResult)
}
