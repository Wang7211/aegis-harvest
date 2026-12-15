package chaincode

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/golang/protobuf/ptypes"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
)

// 定义合约结构体
type SmartContract struct {
	contractapi.Contract
}

var legacyUserPattern = regexp.MustCompile(`^[0-9]{19}$`)
var legacyTracePattern = regexp.MustCompile(`^[0-9]{18}$`)

// replaceImagePlaceholder 将图片占位符替换为实际的txid文件名
// 支持多图片，用逗号分隔
// 单图: "txid_pending.png" -> "abc123.png"
// 多图: "txid_pending_1.png,txid_pending_2.jpg" -> "abc123_1.png,abc123_2.jpg"
func replaceImagePlaceholder(imgArg string, txid string) string {
	if imgArg == "" {
		return ""
	}
	// 处理多图片（逗号分隔）
	parts := strings.Split(imgArg, ",")
	var results []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "txid_pending_") {
			// 多图格式: txid_pending_1.png -> txid_1.png
			suffix := strings.TrimPrefix(part, "txid_pending_")
			results = append(results, txid+"_"+suffix)
		} else if strings.HasPrefix(part, "txid_pending.") {
			// 单图格式: txid_pending.png -> txid.png
			ext := strings.TrimPrefix(part, "txid_pending.")
			results = append(results, txid+"."+ext)
		} else {
			results = append(results, part)
		}
	}
	return strings.Join(results, ",")
}

// 注册用户
func (s *SmartContract) RegisterUser(ctx contractapi.TransactionContextInterface, userID string, userType string, realInfoHash string) error {
	if !legacyUserPattern.MatchString(userID) {
		return fmt.Errorf("numeric account identifier required")
	}
	if userType != "消费者" && userType != "平台管理员" {
		return fmt.Errorf("business roles are issued through approved workspace memberships")
	}
	if userType == "平台管理员" {
		if e := wsAdmin(ctx); e != nil {
			return e
		}
	}
	if existing, e := ctx.GetStub().GetState(userID); e != nil {
		return e
	} else if existing != nil {
		var old User
		if json.Unmarshal(existing, &old) == nil && old.UserID == userID && old.UserType == userType && old.RealInfoHash == realInfoHash {
			return nil
		}
		return fmt.Errorf("account already registered")
	}
	user := User{
		UserID:       userID,
		UserType:     userType,
		RealInfoHash: realInfoHash, // 实名认证信息哈希
		FruitList:    []*Fruit{},   // 用户的农产品列表初始化为空
	}
	userAsBytes, err := json.Marshal(user)
	if err != nil {
		return err
	}
	err = ctx.GetStub().PutState(userID, userAsBytes)
	if err != nil {
		return err
	}
	return nil
}

// 农产品上链，传入用户ID、农产品上链信息
func (s *SmartContract) Uplink(ctx contractapi.TransactionContextInterface, userID string, traceability_code string, arg1 string, arg2 string, arg3 string, arg4 string, arg5 string, arg6 string, arg7 string, arg8 string) (string, error) {
	return "", fmt.Errorf("legacy write API retired; use signed workspace events")
}

func (s *SmartContract) addFruit(ctx contractapi.TransactionContextInterface, userID string, fruit *Fruit) error {
	userBytes, err := ctx.GetStub().GetState(userID)
	if err != nil {
		return fmt.Errorf("failed to read from world state: %v", err)
	}
	if userBytes == nil {
		return fmt.Errorf("the user %s does not exist", userID)
	}
	// 将返回的结果转换为User结构体
	var user User
	err = json.Unmarshal(userBytes, &user)
	if err != nil {
		return err
	}
	// 遍历用户的农产品列表，检查是否已经存在该农产品
	for _, existingFruit := range user.FruitList {
		if existingFruit.Traceability_code == fruit.Traceability_code {
			return fmt.Errorf("the fruit with traceability code %s already exists in user %s's fruit list", fruit.Traceability_code, userID)
		}
	}
	// 如果不存在，则将农产品添加到用户的农产品列表中
	user.FruitList = append(user.FruitList, fruit)
	userAsBytes, err := json.Marshal(user)
	if err != nil {
		return err
	}
	err = ctx.GetStub().PutState(userID, userAsBytes)
	if err != nil {
		return err
	}
	return nil
}

// 获取用户类型
func (s *SmartContract) GetUserType(ctx contractapi.TransactionContextInterface, userID string) (string, error) {
	userBytes, err := ctx.GetStub().GetState(userID)
	if err != nil {
		return "", fmt.Errorf("failed to read from world state: %v", err)
	}
	if userBytes == nil {
		return "", fmt.Errorf("the user %s does not exist", userID)
	}
	// 将返回的结果转换为User结构体
	var user User
	err = json.Unmarshal(userBytes, &user)
	if err != nil {
		return "", err
	}
	return user.UserType, nil
}

// 获取用户信息
func (s *SmartContract) GetUserInfo(ctx contractapi.TransactionContextInterface, userID string) (*User, error) {
	userBytes, err := ctx.GetStub().GetState(userID)
	if err != nil {
		return &User{}, fmt.Errorf("failed to read from world state: %v", err)
	}
	if userBytes == nil {
		return &User{}, fmt.Errorf("the user %s does not exist", userID)
	}
	// 将返回的结果转换为User结构体
	var user User
	err = json.Unmarshal(userBytes, &user)
	if err != nil {
		return &User{}, err
	}
	return &user, nil
}

// 获取农产品的上链信息
func (s *SmartContract) GetFruitInfo(ctx contractapi.TransactionContextInterface, traceability_code string) (*Fruit, error) {
	FruitAsBytes, err := ctx.GetStub().GetState(traceability_code)
	if err != nil {
		return &Fruit{}, fmt.Errorf("failed to read from world state: %v", err)
	}

	// 将返回的结果转换为Fruit结构体
	var fruit Fruit
	if FruitAsBytes != nil {
		err = json.Unmarshal(FruitAsBytes, &fruit)
		if err != nil {
			return &Fruit{}, fmt.Errorf("failed to unmarshal fruit: %v", err)
		}
		if fruit.Traceability_code != "" {
			return &fruit, nil
		}
	}
	return &Fruit{}, fmt.Errorf("the fruit %s does not exist", traceability_code)
}

// 获取用户的农产品ID列表
func (s *SmartContract) GetFruitList(ctx contractapi.TransactionContextInterface, userID string) ([]*Fruit, error) {
	userBytes, err := ctx.GetStub().GetState(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to read from world state: %v", err)
	}
	if userBytes == nil {
		return nil, fmt.Errorf("the user %s does not exist", userID)
	}
	// 将返回的结果转换为User结构体
	var user User
	err = json.Unmarshal(userBytes, &user)
	if err != nil {
		return nil, err
	}
	// Store ownership links as before, but return each product's current state.
	current := make([]*Fruit, 0, len(user.FruitList))
	for _, item := range user.FruitList {
		latest, err := s.GetFruitInfo(ctx, item.Traceability_code)
		if err != nil {
			return nil, err
		}
		current = append(current, latest)
	}
	return current, nil
}

// 获取所有的农产品信息
func (s *SmartContract) GetAllFruitInfo(ctx contractapi.TransactionContextInterface) ([]Fruit, error) {
	fruitListAsBytes, err := ctx.GetStub().GetStateByRange("", "")
	if err != nil {
		return nil, fmt.Errorf("failed to read from world state: %v", err)
	}
	defer fruitListAsBytes.Close()
	var fruits []Fruit
	for fruitListAsBytes.HasNext() {
		queryResponse, err := fruitListAsBytes.Next()
		if err != nil {
			return nil, err
		}
		var fruit Fruit
		if !legacyTracePattern.MatchString(queryResponse.Key) {
			continue
		}
		err = json.Unmarshal(queryResponse.Value, &fruit)
		if err != nil {
			return nil, err
		}
		// 过滤非农产品的信息
		if fruit.Traceability_code != "" {
			fruits = append(fruits, fruit)
		}
	}
	return fruits, nil
}

// 获取农产品上链历史
func (s *SmartContract) GetFruitHistory(ctx contractapi.TransactionContextInterface, traceability_code string) ([]HistoryQueryResult, error) {
	log.Printf("GetAssetHistory: ID %v", traceability_code)

	resultsIterator, err := ctx.GetStub().GetHistoryForKey(traceability_code)
	if err != nil {
		return nil, err
	}
	defer resultsIterator.Close()

	var records []HistoryQueryResult
	for resultsIterator.HasNext() {
		response, err := resultsIterator.Next()
		if err != nil {
			return nil, err
		}

		var fruit Fruit
		if len(response.Value) > 0 {
			err = json.Unmarshal(response.Value, &fruit)
			if err != nil {
				return nil, err
			}
		} else {
			fruit = Fruit{
				Traceability_code: traceability_code,
			}
		}

		timestamp, err := ptypes.Timestamp(response.Timestamp)
		if err != nil {
			return nil, err
		}
		// 指定目标时区
		targetLocation, err := time.LoadLocation("Asia/Shanghai")
		if err != nil {
			return nil, err
		}

		// 将时间戳转换到目标时区
		timestamp = timestamp.In(targetLocation)
		// 格式化时间戳为指定格式的字符串
		formattedTime := timestamp.Format("2006-01-02 15:04:05")

		record := HistoryQueryResult{
			TxId:      response.TxId,
			Timestamp: formattedTime,
			Record:    &fruit,
			IsDelete:  response.IsDelete,
		}
		records = append(records, record)
	}

	return records, nil
}

// ============ 区块链浏览器相关函数 ============

// GetBlockchainInfo 获取区块链基本信息
func (s *SmartContract) GetBlockchainInfo(ctx contractapi.TransactionContextInterface) (string, error) {
	// 获取当前channel的区块链信息
	channelID := ctx.GetStub().GetChannelID()

	// 构造QSCC查询
	queryArgs := [][]byte{[]byte("GetChainInfo"), []byte(channelID)}
	response := ctx.GetStub().InvokeChaincode("qscc", queryArgs, "")

	if response.Status != 200 {
		return "", fmt.Errorf("failed to get blockchain info: %s", response.Message)
	}

	return string(response.Payload), nil
}

// GetBlockByNumber 根据区块号获取区块信息
func (s *SmartContract) GetBlockByNumber(ctx contractapi.TransactionContextInterface, blockNumber string) (string, error) {
	channelID := ctx.GetStub().GetChannelID()

	// 构造QSCC查询
	queryArgs := [][]byte{[]byte("GetBlockByNumber"), []byte(channelID), []byte(blockNumber)}
	response := ctx.GetStub().InvokeChaincode("qscc", queryArgs, "")

	if response.Status != 200 {
		return "", fmt.Errorf("failed to get block: %s", response.Message)
	}

	return string(response.Payload), nil
}

// GetRecentBlocks 获取最近N个区块
func (s *SmartContract) GetRecentBlocks(ctx contractapi.TransactionContextInterface, limitStr string) (string, error) {
	channelID := ctx.GetStub().GetChannelID()

	// 首先获取区块链信息以知道当前高度
	queryArgs := [][]byte{[]byte("GetChainInfo"), []byte(channelID)}
	response := ctx.GetStub().InvokeChaincode("qscc", queryArgs, "")

	if response.Status != 200 {
		return "", fmt.Errorf("failed to get blockchain info: %s", response.Message)
	}

	// 这里返回简化的区块信息列表
	// 实际实现需要解析区块链高度，然后逐个获取最近的N个区块
	return string(response.Payload), nil
}

// GetTransactionByID 根据交易ID获取交易信息
func (s *SmartContract) GetTransactionByID(ctx contractapi.TransactionContextInterface, txID string) (string, error) {
	channelID := ctx.GetStub().GetChannelID()

	// 构造QSCC查询
	queryArgs := [][]byte{[]byte("GetTransactionByID"), []byte(channelID), []byte(txID)}
	response := ctx.GetStub().InvokeChaincode("qscc", queryArgs, "")

	if response.Status != 200 {
		return "", fmt.Errorf("failed to get transaction: %s", response.Message)
	}

	return string(response.Payload), nil
}

// GetBlockchainStats 获取区块链统计信息
func (s *SmartContract) GetBlockchainStats(ctx contractapi.TransactionContextInterface) (string, error) {
	channelID := ctx.GetStub().GetChannelID()

	// 获取区块链信息
	queryArgs := [][]byte{[]byte("GetChainInfo"), []byte(channelID)}
	response := ctx.GetStub().InvokeChaincode("qscc", queryArgs, "")

	if response.Status != 200 {
		return "", fmt.Errorf("failed to get blockchain stats: %s", response.Message)
	}

	// 可以在这里添加更多统计信息，如总交易数、总用户数等
	// 这里返回基本的区块链信息
	return string(response.Payload), nil
}
