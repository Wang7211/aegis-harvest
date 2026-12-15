package pkg

// 本文件用于处理链码请求
import (
	"crypto/x509"
	"fmt"
	"log"
	"os"
	"path"
	"sync/atomic"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

const (
	mspID = "Org1MSP"
)

var (
	cryptoPath = fabricEnv("FABRIC_CRYPTO_PATH", "../../blockchain/network/organizations/peerOrganizations/org1.example.com")
	certPath   = cryptoPath + "/users/User1@org1.example.com/msp/signcerts/User1@org1.example.com-cert.pem"
	keyPath    = cryptoPath + "/users/User1@org1.example.com/msp/keystore/"
)

func fabricEnv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// PeerConfig 表示一个 Peer 配置
type PeerConfig struct {
	Address     string
	HostName    string
	TLSCertPath string
}

var (
	// 配置多个 peer 端点
	// TODO: peer1 currently has certificate validation issues with peer0, only using peer0
	peerConfigs = []PeerConfig{
		{
			Address:     fabricEnv("FABRIC_PEER_ENDPOINT", "127.0.0.1:7051"),
			HostName:    "peer0.org1.example.com",
			TLSCertPath: cryptoPath + "/peers/peer0.org1.example.com/tls/ca.crt",
		},
		// {
		// 	Address:     "127.0.0.1:8051",
		// 	HostName:    "peer1.org1.example.com",
		// 	TLSCertPath: cryptoPath + "/peers/peer1.org1.example.com/tls/ca.crt",
		// },
	}

	// 轮询计数器
	peerCounter uint64
)

// 使用轮询策略选择 peer
func selectPeer() PeerConfig {
	count := atomic.AddUint64(&peerCounter, 1)
	index := int(count-1) % len(peerConfigs)
	peer := peerConfigs[index]
	log.Printf("Selected peer: %s (%s)", peer.HostName, peer.Address)
	return peer
}

// 尝试连接到可用的 peer（带故障转移）
func tryConnectToPeers() (*grpc.ClientConn, PeerConfig, error) {
	var lastErr error

	// 尝试连接所有 peer
	for i := 0; i < len(peerConfigs); i++ {
		peer := selectPeer()

		certificate, err := loadCertificate(peer.TLSCertPath)
		if err != nil {
			log.Printf("Failed to load certificate for %s: %v", peer.HostName, err)
			lastErr = err
			continue
		}

		certPool := x509.NewCertPool()
		certPool.AddCert(certificate)
		transportCredentials := credentials.NewClientTLSFromCert(certPool, peer.HostName)

		// Resolve the Docker service when dialing, as the previous grpc.Dial path did.
		// The default DNS resolver also queries service-config TXT records, which
		// can stall on Docker's embedded DNS when forwarding external lookups.
		connection, err := grpc.NewClient("passthrough:///"+peer.Address, grpc.WithTransportCredentials(transportCredentials))
		if err != nil {
			log.Printf("Failed to connect to %s (%s): %v", peer.HostName, peer.Address, err)
			lastErr = err
			continue
		}

		log.Printf("✓ Successfully connected to %s (%s)", peer.HostName, peer.Address)
		return connection, peer, nil
	}

	return nil, PeerConfig{}, fmt.Errorf("failed to connect to any peer, last error: %w", lastErr)
}

// 链码查询
func ChaincodeQuery(fcn string, arg string) (string, error) {
	contract, conn, gw := GetContract()
	defer conn.Close()
	defer gw.Close()
	evaluateResult, err := contract.EvaluateTransaction(fcn, arg)
	if err != nil {
		return "", fmt.Errorf("failed to evaluate transaction: %w", err)
	}
	fmt.Printf("*** evaluateResult:%s\n", evaluateResult)
	return string(evaluateResult), nil

}

// 链码调用，返回交易ID
func ChaincodeInvoke(fcn string, args []string) (string, error) {
	contract, conn, gw := GetContract()
	defer conn.Close()
	defer gw.Close()
	// Gateway SDK 会自动通过连接的 peer 协调多组织背书
	submitResult, commit, err := contract.SubmitAsync(fcn,
		client.WithArguments(args...))
	if err != nil {
		return "", fmt.Errorf("failed to submit transaction asynchronously: %w", err)
	}
	fmt.Printf("*** Successfully submitted transaction :%v", string(submitResult))
	fmt.Println("*** Waiting for transaction commit.")

	if commitStatus, err := commit.Status(); err != nil {
		return "", fmt.Errorf("failed to get commit status: %w", err)
	} else if !commitStatus.Successful {
		return "", fmt.Errorf("transaction %s failed to commit with status: %d", commitStatus.TransactionID, int32(commitStatus.Code))
	}

	fmt.Printf("*** Transaction committed successfully\n")
	return commit.TransactionID(), nil

}

func GetContract() (*client.Contract, *grpc.ClientConn, *client.Gateway) {
	// The gRPC client connection should be shared by all Gateway connections to this endpoint
	clientConnection := newGrpcConnection()
	// defer clientConnection.Close()

	id := newIdentity()
	sign := newSign()

	// Create a Gateway connection for a specific client identity
	// 禁用发现服务，因为在负载均衡场景下连接的 peer 可能会变化
	gw, err := client.Connect(
		id,
		client.WithSign(sign),
		client.WithClientConnection(clientConnection),
		// Default timeouts for different gRPC calls
		client.WithEvaluateTimeout(5*time.Second),
		client.WithEndorseTimeout(15*time.Second),
		client.WithSubmitTimeout(5*time.Second),
		client.WithCommitStatusTimeout(1*time.Minute),
	)
	if err != nil {
		panic(err)
	}
	// defer gw.Close()

	// Override default values for chaincode and channel name as they may differ in testing contexts.
	chaincodeName := "trace"
	if ccname := os.Getenv("CHAINCODE_NAME"); ccname != "" {
		chaincodeName = ccname
	}

	channelName := "mychannel"
	if cname := os.Getenv("CHANNEL_NAME"); cname != "" {
		channelName = cname
	}
	network := gw.GetNetwork(channelName)
	contract := network.GetContract(chaincodeName)

	return contract, clientConnection, gw
}

// newIdentity creates a client identity for this Gateway connection using an X.509 certificate.
func newIdentity() *identity.X509Identity {
	certificate, err := loadCertificate(certPath)
	if err != nil {
		panic(err)
	}

	id, err := identity.NewX509Identity(mspID, certificate)
	if err != nil {
		panic(err)
	}

	return id
}

// newSign creates a function that generates a digital signature from a message digest using a private key.
func newSign() identity.Sign {
	files, err := os.ReadDir(keyPath)
	if err != nil {
		panic(fmt.Errorf("failed to read private key directory: %w", err))
	}
	privateKeyPEM, err := os.ReadFile(path.Join(keyPath, files[0].Name()))

	if err != nil {
		panic(fmt.Errorf("failed to read private key file: %w", err))
	}

	privateKey, err := identity.PrivateKeyFromPEM(privateKeyPEM)
	if err != nil {
		panic(err)
	}

	sign, err := identity.NewPrivateKeySign(privateKey)
	if err != nil {
		panic(err)
	}

	return sign
}

// newGrpcConnection creates a gRPC connection to the Gateway server with load balancing and failover.
func newGrpcConnection() *grpc.ClientConn {
	connection, peer, err := tryConnectToPeers()
	if err != nil {
		log.Printf("✗ Failed to connect to any peer: %v", err)
		panic(err)
	}

	log.Printf("✓ Using peer: %s (%s)", peer.HostName, peer.Address)
	return connection
}

func loadCertificate(filename string) (*x509.Certificate, error) {
	certificatePEM, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read certificate file: %w", err)
	}
	return identity.CertificateFromPEM(certificatePEM)
}
