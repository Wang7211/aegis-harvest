package controller

import (
	"backend/model"
	"backend/pkg"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func Register(c *gin.Context) {
	// 将用户信息存入mysql数据库
	var user model.MysqlUser
	var requestData struct {
		Username string `json:"username"`
		Password string `json:"password"`
		UserType string `json:"userType"`
	}

	// 支持JSON格式和Form格式
	if c.ContentType() == "application/json" {
		if err := c.ShouldBindJSON(&requestData); err != nil {
			c.JSON(200, gin.H{
				"message": "register failed：invalid request format",
			})
			return
		}
	} else {
		requestData.Username = c.PostForm("username")
		requestData.Password = c.PostForm("password")
		requestData.UserType = c.PostForm("userType")
	}

	requestData.Username = strings.TrimSpace(requestData.Username)
	if utf8.RuneCountInString(requestData.Username) < 2 || utf8.RuneCountInString(requestData.Username) > 40 || len(requestData.Password) < 8 || len(requestData.Password) > 72 {
		c.JSON(400, gin.H{"code": 400, "message": "用户名需为 2–40 个字符，密码需为 8–72 字节"})
		return
	}
	user.UserID = pkg.GenerateID()
	requestData.UserType = "消费者"
	user.Username = requestData.Username
	user.Password = requestData.Password
	user.RealInfo = pkg.EncryptByMD5(requestData.Username)
	user.Type = requestData.UserType
	err := pkg.InsertUser(&user)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "register failed：" + err.Error(),
		})
		return
	}
	// 将用户信息存入区块链
	// userID string, userType string, realInfoHash string
	// 将post请求的参数封装成一个数组args
	var args []string
	args = append(args, user.UserID)
	args = append(args, requestData.UserType)
	args = append(args, user.RealInfo)
	res, err := pkg.ChaincodeInvoke("RegisterUser", args)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "register failed：" + err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"code":    200,
		"message": "register success",
		"txid":    res,
	})
}

func Login(c *gin.Context) {
	var user model.MysqlUser
	var requestData struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	// 支持JSON格式和Form格式
	if c.ContentType() == "application/json" {
		if err := c.ShouldBindJSON(&requestData); err != nil {
			c.JSON(200, gin.H{
				"message": "login failed：invalid request format",
			})
			return
		}
	} else {
		requestData.Username = c.PostForm("username")
		requestData.Password = c.PostForm("password")
	}

	user.Username = requestData.Username
	user.Password = requestData.Password
	// 获取用户ID
	var err error
	user.UserID, err = pkg.GetUserID(user.Username)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "没有找到该用户",
		})
		return
	}
	userType, err := GetUserType(user.UserID)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "login failed:" + err.Error(),
		})
		return
	}
	err = pkg.Login(&user)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "login failed:" + err.Error(),
		})
		return
	}

	// 生成jwt
	jwt, err := pkg.GenToken(user.UserID, userType)
	if err != nil {
		c.JSON(200, gin.H{
			"message": "login failed:" + err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"code":    200,
		"message": "login success",
		"jwt":     jwt,
	})
}

func Logout(c *gin.Context) {
	c.JSON(200, gin.H{
		"code":    200,
		"message": "logout success",
	})
}

// 获取用户类型
func GetUserType(userID string) (string, error) {
	userType, err := pkg.ChaincodeQuery("GetUserType", userID)
	if err != nil {
		return "", err
	}
	return userType, nil
}

// 获取用户信息
func GetInfo(c *gin.Context) {
	userID, exist := c.Get("userID")
	if !exist {
		c.JSON(200, gin.H{
			"message": "get user type failed",
		})
		return
	}

	userType, err := GetUserType(userID.(string))
	if err != nil {
		c.JSON(200, gin.H{
			"message": "get user type failed" + err.Error(),
		})
		return
	}

	username, err := pkg.GetUsername(userID.(string))
	if err != nil {
		c.JSON(200, gin.H{
			"message": "get user name failed" + err.Error(),
		})
		return
	}

	c.JSON(200, gin.H{
		"code":     200,
		"message":  "get user type success",
		"userType": userType,
		"username": username,
	})
}
