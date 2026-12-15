package pkg

import (
	"database/sql"
	"fmt"
	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"os"
	"path/filepath"
	"time"
)

func WorkspaceDB() *sql.DB { return db }

// Use the submitting enterprise's MSP, in addition to the end-user signature
// verified by chaincode. Never select an MSP from a request header.
func WorkspaceInvoke(org int, fcn string, args ...string) (string, error) {
	if org < 1 || org > 5 {
		return "", fmt.Errorf("invalid organization MSP")
	}
	return workspaceCall(org, fcn, true, args...)
}
func WorkspaceQuery(fcn string, args ...string) (string, error) {
	return workspaceCall(1, fcn, false, args...)
}
func workspaceCall(org int, fcn string, write bool, args ...string) (string, error) {
	conn, _, e := tryConnectToPeers()
	if e != nil {
		return "", e
	}
	defer conn.Close()
	base := filepath.Dir(cryptoPath)
	name := fmt.Sprintf("org%d.example.com", org)
	root := filepath.Join(base, name, "users", "User1@"+name, "msp")
	cert, e := loadCertificate(filepath.Join(root, "signcerts", "User1@"+name+"-cert.pem"))
	if e != nil {
		return "", e
	}
	id, e := identity.NewX509Identity(fmt.Sprintf("Org%dMSP", org), cert)
	if e != nil {
		return "", e
	}
	files, e := os.ReadDir(filepath.Join(root, "keystore"))
	if e != nil || len(files) != 1 {
		return "", fmt.Errorf("organization signing key unavailable")
	}
	pem, e := os.ReadFile(filepath.Join(root, "keystore", files[0].Name()))
	if e != nil {
		return "", e
	}
	key, e := identity.PrivateKeyFromPEM(pem)
	if e != nil {
		return "", e
	}
	sign, e := identity.NewPrivateKeySign(key)
	if e != nil {
		return "", e
	}
	gw, e := client.Connect(id, client.WithSign(sign), client.WithClientConnection(conn), client.WithEvaluateTimeout(10*time.Second), client.WithEndorseTimeout(30*time.Second), client.WithCommitStatusTimeout(90*time.Second))
	if e != nil {
		return "", e
	}
	defer gw.Close()
	contract := gw.GetNetwork("mychannel").GetContract("trace")
	if !write {
		b, e := contract.EvaluateTransaction(fcn, args...)
		return string(b), e
	}
	_, commit, e := contract.SubmitAsync(fcn, client.WithArguments(args...))
	if e != nil {
		return "", e
	}
	status, e := commit.Status()
	if e != nil {
		return "", e
	}
	if !status.Successful {
		return "", fmt.Errorf("ledger validation failed: %d", status.Code)
	}
	return commit.TransactionID(), nil
}
