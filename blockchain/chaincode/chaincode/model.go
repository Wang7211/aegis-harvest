package chaincode

/*
定义用户结构体
用户ID
用户类型
实名认证信息哈希,包括用户注册的姓名、身份证号、手机号、注册平台同意协议签名的哈希
农产品列表
*/
type User struct {
	UserID       string   `json:"userID"`
	UserType     string   `json:"userType"`
	RealInfoHash string   `json:"realInfoHash"`
	FruitList    []*Fruit `json:"fruitList"`
}

/*
定义农产品结构体
溯源码
种植户输入（Org1: PlantMSP）
质检机构输入（Org5: InspectMSP）
工厂输入（Org2: ProcessMSP）
物流运输（Org4: LogisticsMSP - 工厂 → 商店）
商店输入（Org3: RetailMSP）
*/
type Fruit struct {
	Traceability_code string          `json:"traceability_code"`
	Farmer_input      Farmer_input    `json:"farmer_input"`    // Org1: 种植户
	Quality_input     Quality_input   `json:"quality_input"`   // Org5: 质检机构
	Factory_input     Factory_input   `json:"factory_input"`   // Org2: 加工厂
	Logistics_input   Logistics_input `json:"logistics_input"` // Org4: 物流运输（工厂→商店）
	Shop_input        Shop_input      `json:"shop_input"`      // Org3: 销售方
}

// HistoryQueryResult structure used for handling result of history query
// HistoryQueryResult 结构用于处理历史查询结果
type HistoryQueryResult struct {
	Record    *Fruit `json:"record"`
	TxId      string `json:"txId"`
	Timestamp string `json:"timestamp"`
	IsDelete  bool   `json:"isDelete"`
}

/*
种植户（Org1: PlantMSP）
农产品的溯源码，一物一码，主打高端市场（自动生成）
农产品名称
产地
种植时间（待定）
种植周期（反推种植时间？）
采摘时间
种植户名称
*/
type Farmer_input struct {
	Fa_fruitName   string `json:"fa_fruitName"`   // 农产品名称
	Fa_origin      string `json:"fa_origin"`      // 产地
	Fa_plantTime   string `json:"fa_plantTime"`   // 种植时间
	Fa_pickingTime string `json:"fa_pickingTime"` // 采摘时间
	Fa_farmerName  string `json:"fa_farmerName"`  // 种植户名称
	Fa_img         string `json:"fa_img"`         // 图片链接
	Fa_Txid        string `json:"fa_txid"`        // 交易ID
	Fa_Timestamp   string `json:"fa_timestamp"`   // 时间戳
}

// 质检机构输入（Org5: InspectMSP）
// 在工厂加工之前需要第三方原料质检机构确保原料的质量
// 背书策略：'InspectMSP.peer'（质检机构权威发布）
type Quality_input struct {
	Qa_reportID   string `json:"qa_reportID"`   // 质检报告ID
	Qa_result     string `json:"qa_result"`     // 检测结果 ("合格", "不合格")
	Qa_inspector  string `json:"qa_inspector"`  // 检验员姓名
	Qa_agencyName string `json:"qa_agencyName"` // 质检机构名称
	Qa_img        string `json:"qa_img"`        // 质检报告图片链接
	Qa_Txid       string `json:"qa_txid"`       // 交易ID
	Qa_Timestamp  string `json:"qa_timestamp"`  // 时间戳
}

/*
工厂（加工厂 - Org2: ProcessMSP）
商品名称
生产批次
生产负责人（考虑，可以追责到人？）
生产工时（反推原料入厂时间？）
出厂时间（可以防止黑心商家修改时间）
工厂名称与厂址
（负责人？）联系电话（待定）
*/
type Factory_input struct {
	Fac_productName     string `json:"fac_productName"`
	Fac_productionbatch string `json:"fac_productionbatch"` // 生产批次
	Fac_productionTime  string `json:"fac_productionTime"`  // 出厂时间
	Fac_factoryName     string `json:"fac_factoryName"`     // 工厂名称
	Fac_contactNumber   string `json:"fac_contactNumber"`   // 联系电话
	Fac_img             string `json:"fac_img"`             // 图片链接
	Fac_Txid            string `json:"fac_txid"`            // 交易ID
	Fac_Timestamp       string `json:"fac_timestamp"`       // 时间戳
}

/*
物流运输（Org4: LogisticsMSP）
用途：工厂 → 商店的成品运输
参与方：工厂(Org2) + 物流(Org4) + 商店(Org3)
背书策略：AND('ProcessMSP.peer', 'LogisticsMSP.peer')
*/
type Logistics_input struct {
	DriverName     string `json:"driverName"`     // 司机姓名
	DriverPhone    string `json:"driverPhone"`    // 司机电话
	VehicleNumber  string `json:"vehicleNumber"`  // 车牌号
	DepartureTime  string `json:"departureTime"`  // 发货时间
	ArrivalTime    string `json:"arrivalTime"`    // 到货时间
	TransportRoute string `json:"transportRoute"` // 运输路线
	Temperature    string `json:"temperature"`    // 运输温度（冷链）
	Signature      string `json:"signature"`      // 收货签名哈希
	Img            string `json:"img"`            // 运输照片
	Txid           string `json:"txid"`           // 交易ID
	Timestamp      string `json:"timestamp"`      // 时间戳
}

/*
商店（销售商 - Org3: RetailMSP）
存入时间
销售时间
商店名称
商店位置
商店电话
*/
type Shop_input struct {
	Sh_storeTime   string `json:"sh_storeTime"`
	Sh_sellTime    string `json:"sh_sellTime"`
	Sh_shopName    string `json:"sh_shopName"`
	Sh_shopAddress string `json:"sh_shopAddress"` // 商店位置
	Sh_shopPhone   string `json:"sh_shopPhone"`   // 联系电话
	Sh_img         string `json:"sh_img"`         // 图片链接
	Sh_Txid        string `json:"sh_txid"`        // 交易ID
	Sh_Timestamp   string `json:"sh_timestamp"`   // 时间戳
}
