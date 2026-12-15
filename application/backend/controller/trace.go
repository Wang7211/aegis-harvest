package controller

import (
	"backend/pkg"
	"fmt"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

// 保存了农产品上链与查询的函数

func Uplink(c *gin.Context) {
	if os.Getenv("BOOTSTRAP_ADMIN") != "" {
		c.JSON(409, gin.H{"code": 409, "message": "请在协作工作台创建批次并办理任务；历史溯源记录仍可查询"})
		return
	}
	// 与userID不一样，取ID从第二位作为溯源码，即18位，雪花ID的结构如下（转化为10进制共19位）：
	// +--------------------------------------------------------------------------+
	// | 1 Bit Unused | 41 Bit Timestamp |  10 Bit NodeID  |   12 Bit Sequence ID |
	// +--------------------------------------------------------------------------+
	farmer_traceability_code := pkg.GenerateID()[1:]

	// 获取多个上传文件
	form, _ := c.MultipartForm()
	var files []*struct {
		ext  string
		data interface{}
	}
	var fileExts []string

	if form != nil && form.File["files"] != nil {
		for _, file := range form.File["files"] {
			ext := pkg.GetFileExt(file.Filename)
			fileExts = append(fileExts, ext)
			files = append(files, &struct {
				ext  string
				data interface{}
			}{ext: ext, data: file})
		}
	}

	// 构建参数，此时图片字段使用占位符
	args, err := buildArgs(c, farmer_traceability_code, len(files) > 0, fileExts)
	if err != nil {
		c.JSON(200, gin.H{
			"message": err.Error(),
		})
		return
	}

	// 提交交易获取txid
	txid, err := pkg.ChaincodeInvoke("Uplink", args)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "uplink failed: " + err.Error(),
		})
		return
	}

	// 如果有文件，用txid作为文件名前缀保存多个文件
	if form != nil && form.File["files"] != nil {
		for i, file := range form.File["files"] {
			ext := pkg.GetFileExt(file.Filename)
			var newFileName string
			if len(form.File["files"]) == 1 {
				newFileName = fmt.Sprintf("%s.%s", txid, ext)
			} else {
				newFileName = fmt.Sprintf("%s_%d.%s", txid, i+1, ext)
			}
			savePath := fmt.Sprintf("files/images/%s", newFileName)
			if err := c.SaveUploadedFile(file, savePath); err != nil {
				fmt.Printf("Warning: failed to save image %d: %v\n", i+1, err)
			}
		}
	}

	c.JSON(200, gin.H{
		"code":              200,
		"message":           "uplink success",
		"txid":              txid,
		"traceability_code": args[1],
	})
}

// 获取农产品的上链信息
func GetFruitInfo(c *gin.Context) {
	res, err := pkg.ChaincodeQuery("GetFruitInfo", c.PostForm("traceability_code"))
	if err != nil {
		c.JSON(200, gin.H{
			"message": "查询失败：" + err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"code":    200,
		"message": "query success",
		"data":    res,
	})

}

// 获取用户的农产品ID列表
func GetFruitList(c *gin.Context) {
	userID, _ := c.Get("userID")
	res, err := pkg.ChaincodeQuery("GetFruitList", userID.(string))
	if err != nil {
		c.JSON(200, gin.H{
			"message": "query failed" + err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"code":    200,
		"message": "query success",
		"data":    res,
	})
}

// 获取所有的农产品信息
func GetAllFruitInfo(c *gin.Context) {
	res, err := pkg.ChaincodeQuery("GetAllFruitInfo", "")
	fmt.Print("res", res)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "query failed" + err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"code":    200,
		"message": "query success",
		"data":    res,
	})
}

// 获取农产品上链历史
// func (s *SmartContract) GetFruitHistory(ctx contractapi.TransactionContextInterface, traceability_code string) ([]HistoryQueryResult, error) {
func GetFruitHistory(c *gin.Context) {
	res, err := pkg.ChaincodeQuery("GetFruitHistory", c.PostForm("traceability_code"))
	if err != nil {
		c.JSON(200, gin.H{
			"message": "query failed" + err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"code":    200,
		"message": "query success",
		"data":    res,
	})
}

func buildArgs(c *gin.Context, farmer_traceability_code string, hasFile bool, fileExts []string) ([]string, error) {
	var args []string
	userID, _ := c.Get("userID")
	userType, _ := pkg.ChaincodeQuery("GetUserType", userID.(string))
	args = append(args, userID.(string))
	fmt.Print(userID)
	// 种植户不需要输入溯源码，其他用户需要，通过雪花算法生成ID
	if userType == "种植户" {
		args = append(args, farmer_traceability_code)
	} else {
		// 检查溯源码是否正确
		res, err := pkg.ChaincodeQuery("GetFruitInfo", c.PostForm("traceability_code"))
		if res == "" || err != nil || len(c.PostForm("traceability_code")) != 18 {
			return nil, fmt.Errorf("请检查溯源码是否正确")
		}
		args = append(args, c.PostForm("traceability_code"))
	}
	args = append(args, c.PostForm("arg1"))
	args = append(args, c.PostForm("arg2"))
	args = append(args, c.PostForm("arg3"))
	args = append(args, c.PostForm("arg4"))

	// 图片占位符，根据用户类型放在不同位置
	// 质检机构: arg5 是图片
	// 其他角色（种植户、工厂、商店）: arg6 是图片
	// 物流: arg8 是图片（最后一个）
	// 多图片用逗号分隔: txid_pending_1.jpg,txid_pending_2.png
	imgPlaceholder := ""
	if hasFile && len(fileExts) > 0 {
		var placeholders []string
		for i, ext := range fileExts {
			if len(fileExts) == 1 {
				placeholders = append(placeholders, fmt.Sprintf("txid_pending.%s", ext))
			} else {
				placeholders = append(placeholders, fmt.Sprintf("txid_pending_%d.%s", i+1, ext))
			}
		}
		imgPlaceholder = strings.Join(placeholders, ",")
	}

	if userType == "原材料质检机构" {
		// 质检机构: arg5 = 图片, arg6 = 普通字段
		args = append(args, imgPlaceholder)
		args = append(args, c.PostForm("arg6"))
		args = append(args, "") // arg7 占位
		args = append(args, "") // arg8 占位
	} else if userType == "物流" {
		// 物流: arg5 = 到货时间, arg6 = 运输路线, arg7 = 温度, arg8 = 图片
		args = append(args, c.PostForm("arg5"))
		args = append(args, c.PostForm("arg6"))
		args = append(args, c.PostForm("arg7"))
		args = append(args, imgPlaceholder)
	} else {
		// 种植户、工厂、商店: arg5 = 普通字段, arg6 = 图片
		args = append(args, c.PostForm("arg5"))
		args = append(args, imgPlaceholder)
		args = append(args, "") // arg7 占位
		args = append(args, "") // arg8 占位
	}

	return args, nil
}

func GetImg(c *gin.Context) {
	filename := c.Param("filename")
	filePath := fmt.Sprintf("files/images/%s", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(404, gin.H{
			"message": "file not found",
		})
		return
	}
	c.File(filePath)
}
