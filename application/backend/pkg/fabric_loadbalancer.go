package pkg

// 负载均衡实现
// 负载均衡示例：如何在多个 peer 之间分配请求
// 这个文件展示了实现负载均衡的几种策略

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hyperledger/fabric-gateway/pkg/client"
	"google.golang.org/grpc"
)

// PeerEndpoint 表示一个 Peer 节点端点
type PeerEndpoint struct {
	Address     string // peer 地址，如 "127.0.0.1:7051"
	HostName    string // peer 主机名，如 "peer0.org1.example.com"
	TLSCertPath string // TLS 证书路径
	Available   bool   // 节点是否可用
	LastCheck   time.Time
}

// LoadBalancer 负载均衡器
type LoadBalancer struct {
	peers   []PeerEndpoint
	counter uint64 // 用于轮询策略
	mu      sync.RWMutex
}

// 创建负载均衡器
func NewLoadBalancer() *LoadBalancer {
	return &LoadBalancer{
		peers: []PeerEndpoint{
			{
				Address:     "127.0.0.1:7051",
				HostName:    "peer0.org1.example.com",
				TLSCertPath: cryptoPath + "/peers/peer0.org1.example.com/tls/ca.crt",
				Available:   true,
			},
			{
				Address:     "127.0.0.1:8051",
				HostName:    "peer1.org1.example.com",
				TLSCertPath: cryptoPath + "/peers/peer1.org1.example.com/tls/ca.crt",
				Available:   true,
			},
		},
	}
}

// 策略 1: 轮询（Round Robin）
// 依次选择每个 peer，确保请求均匀分布
func (lb *LoadBalancer) SelectByRoundRobin() *PeerEndpoint {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	if len(lb.peers) == 0 {
		return nil
	}

	// 原子递增计数器
	count := atomic.AddUint64(&lb.counter, 1)
	index := int(count-1) % len(lb.peers)

	// 跳过不可用的节点
	for i := 0; i < len(lb.peers); i++ {
		peer := &lb.peers[index]
		if peer.Available {
			return peer
		}
		index = (index + 1) % len(lb.peers)
	}

	// 如果所有节点都不可用，返回第一个
	return &lb.peers[0]
}

// 策略 2: 随机选择
// 随机选择一个可用的 peer
func (lb *LoadBalancer) SelectByRandom() *PeerEndpoint {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	if len(lb.peers) == 0 {
		return nil
	}

	// 简单的随机选择（基于时间）
	index := int(time.Now().UnixNano()) % len(lb.peers)

	// 找到第一个可用的节点
	for i := 0; i < len(lb.peers); i++ {
		peer := &lb.peers[(index+i)%len(lb.peers)]
		if peer.Available {
			return peer
		}
	}

	return &lb.peers[0]
}

// 策略 3: 主备模式（Active-Passive）
// 优先使用主节点，主节点不可用时切换到备节点
func (lb *LoadBalancer) SelectByActivePassive() *PeerEndpoint {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	if len(lb.peers) == 0 {
		return nil
	}

	// 优先返回第一个可用的节点（主节点）
	for i := range lb.peers {
		if lb.peers[i].Available {
			return &lb.peers[i]
		}
	}

	// 所有节点都不可用，返回第一个（会触发错误）
	return &lb.peers[0]
}

// 标记节点为不可用（故障检测）
func (lb *LoadBalancer) MarkUnavailable(address string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	for i := range lb.peers {
		if lb.peers[i].Address == address {
			lb.peers[i].Available = false
			lb.peers[i].LastCheck = time.Now()
			fmt.Printf("Peer %s marked as unavailable\n", address)
			break
		}
	}
}

// 标记节点为可用（恢复检测）
func (lb *LoadBalancer) MarkAvailable(address string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	for i := range lb.peers {
		if lb.peers[i].Address == address {
			lb.peers[i].Available = true
			lb.peers[i].LastCheck = time.Now()
			fmt.Printf("Peer %s marked as available\n", address)
			break
		}
	}
}

// 健康检查（周期性检查所有节点）
func (lb *LoadBalancer) HealthCheck() {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	for i := range lb.peers {
		peer := &lb.peers[i]

		// 尝试连接 peer
		conn, err := grpc.Dial(peer.Address, grpc.WithInsecure())
		if err != nil {
			peer.Available = false
			fmt.Printf("Health check failed for %s: %v\n", peer.Address, err)
		} else {
			peer.Available = true
			conn.Close()
		}

		peer.LastCheck = time.Now()
	}
}

// 使用示例：带负载均衡的链码查询
func ChaincodeQueryWithLoadBalancing(fcn string, arg string) (string, error) {
	lb := NewLoadBalancer()

	// 选择一个 peer（使用轮询策略）
	peer := lb.SelectByRoundRobin()
	if peer == nil {
		return "", fmt.Errorf("no available peer")
	}

	fmt.Printf("Using peer: %s (%s)\n", peer.HostName, peer.Address)

	// 尝试连接和查询
	// 这里可以集成到 GetContract() 函数中
	// 如果查询失败，可以标记节点不可用并重试其他节点

	// 实际查询逻辑...
	contract, conn, gw := GetContract()
	defer conn.Close()
	defer gw.Close()

	evaluateResult, err := contract.EvaluateTransaction(fcn, arg)
	if err != nil {
		// 如果出错，标记当前 peer 不可用
		lb.MarkUnavailable(peer.Address)

		// 可以实现重试逻辑，选择另一个 peer
		fmt.Printf("Failed to query %s, trying another peer...\n", peer.HostName)

		return "", fmt.Errorf("failed to evaluate transaction: %w", err)
	}

	return string(evaluateResult), nil
}

// 使用示例：带故障转移的链码调用
func ChaincodeInvokeWithFailover(fcn string, args []string) (string, error) {
	lb := NewLoadBalancer()
	maxRetries := 2 // 最多重试 2 次

	for retry := 0; retry < maxRetries; retry++ {
		// 选择 peer（主备模式）
		peer := lb.SelectByActivePassive()
		if peer == nil {
			return "", fmt.Errorf("no available peer")
		}

		fmt.Printf("Attempt %d: Using peer %s\n", retry+1, peer.HostName)

		// 尝试调用
		contract, conn, gw := GetContract()

		submitResult, commit, err := contract.SubmitAsync(fcn, client.WithArguments(args...))
		if err != nil {
			// 标记节点不可用
			lb.MarkUnavailable(peer.Address)

			// 关闭连接
			conn.Close()
			gw.Close()

			// 如果还有重试机会，继续
			if retry < maxRetries-1 {
				fmt.Printf("Failed, retrying with another peer...\n")
				time.Sleep(time.Second) // 短暂延迟
				continue
			}

			return "", fmt.Errorf("all retries failed: %w", err)
		}

		// 等待提交
		commitStatus, err := commit.Status()
		conn.Close()
		gw.Close()

		if err != nil || !commitStatus.Successful {
			lb.MarkUnavailable(peer.Address)

			if retry < maxRetries-1 {
				continue
			}

			return "", fmt.Errorf("transaction commit failed")
		}

		// 成功
		fmt.Printf("Successfully submitted transaction: %s\n", string(submitResult))
		return commit.TransactionID(), nil
	}

	return "", fmt.Errorf("unexpected error in failover logic")
}

// 启动后台健康检查
func StartHealthCheckMonitor(lb *LoadBalancer, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			lb.HealthCheck()
		}
	}()
}

/*
使用示例（在 main.go 中）:

func main() {
	// 创建负载均衡器
	lb := pkg.NewLoadBalancer()

	// 启动健康检查（每30秒检查一次）
	pkg.StartHealthCheckMonitor(lb, 30*time.Second)

	// 在需要查询时使用负载均衡
	result, err := pkg.ChaincodeQueryWithLoadBalancing("GetAllFruitInfo", "")
	if err != nil {
		log.Printf("Query failed: %v", err)
	} else {
		log.Printf("Query result: %s", result)
	}
}
*/
