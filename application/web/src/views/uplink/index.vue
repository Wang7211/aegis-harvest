<template>
  <div class="uplink-container">
    <!-- 用户信息卡片 -->
    <el-card class="user-info-card" shadow="hover">
      <div class="user-info-content">
        <div class="user-avatar">
          <el-icon class="el-icon-user-solid"><UserFilled /></el-icon>
        </div>
        <div class="user-details">
          <div class="user-name">
            <span class="label">当前用户：</span>
            <span class="value">{{ name }}</span>
          </div>
          <div class="user-role">
            <span class="label">用户角色：</span>
            <el-tag :type="getRoleTagType(userType)" size="default" effect="dark">{{ userType }}</el-tag>
          </div>
        </div>
      </div>
    </el-card>

    <!-- 表单卡片 -->
    <el-card class="form-card" shadow="hover">
      <template #header><div v-if="userType !== '消费者'" class="form-header">
        <el-icon class="form-icon"><component :is="menuIcons[getFormIcon(userType)]" /></el-icon>
        <span class="form-title">{{ getFormTitle(userType) }}</span>
      </div></template>
      <el-form ref="form" :model="tracedata" label-width="140px" size="default" class="form-layout">
        <!-- 溯源码（非种植户和消费者） -->
        <div v-show="userType!='种植户'&userType!='消费者'">
          <div class="section-divider">
            <el-icon class="el-icon-key"><Key /></el-icon>
            <span>溯源码信息</span>
          </div>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="溯源码:">
                <el-input v-model="tracedata.traceability_code" placeholder="请输入溯源码" />
              </el-form-item>
            </el-col>
          </el-row>
        </div>

        <!-- 种植户信息 -->
        <div v-show="userType=='种植户'">
          <div class="section-divider">
            <el-icon class="el-icon-sunny"><Sunny /></el-icon>
            <span>农产品基础信息</span>
          </div>
          <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="农产品名称:">
              <el-input v-model="tracedata.Farmer_input.Fa_fruitName" placeholder="请输入农产品名称（如：有机苹果）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="产地:">
              <el-input v-model="tracedata.Farmer_input.Fa_origin" placeholder="请输入产地（如：山东烟台）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="种植时间:">
              <el-input v-model="tracedata.Farmer_input.Fa_plantTime" placeholder="请输入种植时间（如：2024-03-15）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="采摘时间:">
              <el-input v-model="tracedata.Farmer_input.Fa_pickingTime" placeholder="请输入采摘时间（如：2024-10-20）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="种植户名称:">
              <el-input v-model="tracedata.Farmer_input.Fa_farmerName" placeholder="请输入种植户名称" />
            </el-form-item>
          </el-col>
        </el-row>
        </div>

        <!-- 质检机构信息 -->
        <div v-show="userType=='原材料质检机构'">
          <div class="section-divider">
            <el-icon class="el-icon-document-checked"><DocumentChecked /></el-icon>
            <span>质检报告信息</span>
          </div>
          <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="质检报告编号:">
              <el-input v-model="tracedata.Quality_input.Qa_reportID" placeholder="请输入质检报告编号" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="质检结果:">
              <el-select v-model="tracedata.Quality_input.Qa_result" placeholder="请选择质检结果" style="width: 100%">
                <el-option label="合格" value="合格" />
                <el-option label="不合格" value="不合格" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="质检员:">
              <el-input v-model="tracedata.Quality_input.Qa_inspector" placeholder="请输入质检员姓名" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="质检机构名称:">
              <el-input v-model="tracedata.Quality_input.Qa_agencyName" placeholder="请输入质检机构名称" />
            </el-form-item>
          </el-col>
        </el-row>
        </div>

        <!-- 物流信息 -->
        <div v-show="userType=='物流'">
          <div class="section-divider">
            <el-icon class="el-icon-truck"><Van /></el-icon>
            <span>物流运输信息</span>
          </div>
          <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="司机姓名:">
              <el-input v-model="tracedata.Logistics_input.DriverName" placeholder="请输入司机姓名" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="司机电话:">
              <el-input v-model="tracedata.Logistics_input.DriverPhone" placeholder="请输入司机联系电话" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="车牌号:">
              <el-input v-model="tracedata.Logistics_input.VehicleNumber" placeholder="请输入车牌号（如：京A12345）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="发车时间:">
              <el-input v-model="tracedata.Logistics_input.DepartureTime" placeholder="请输入发车时间（如：2024-11-20 08:00）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="到货时间:">
              <el-input v-model="tracedata.Logistics_input.ArrivalTime" placeholder="请输入到货时间（如：2024-11-21 18:00）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="运输路线:">
              <el-input v-model="tracedata.Logistics_input.TransportRoute" placeholder="请输入运输路线（如：北京→上海）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="运输温度:">
              <el-input v-model="tracedata.Logistics_input.Temperature" placeholder="请输入运输温度（如：2-8℃）" />
            </el-form-item>
          </el-col>
        </el-row>
        </div>

        <!-- 工厂信息 -->
        <div v-show="userType=='工厂'">
          <div class="section-divider">
            <el-icon class="el-icon-office-building"><OfficeBuilding /></el-icon>
            <span>生产加工信息</span>
          </div>
          <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="商品名称:">
              <el-input v-model="tracedata.Factory_input.Fac_productName" placeholder="请输入商品名称（如：苹果罐头）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="生产批次:">
              <el-input v-model="tracedata.Factory_input.Fac_productionbatch" placeholder="请输入生产批次号" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="生产时间:">
              <el-input v-model="tracedata.Factory_input.Fac_productionTime" placeholder="请输入生产时间" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="工厂名称与厂址:">
              <el-input v-model="tracedata.Factory_input.Fac_factoryName" placeholder="请输入工厂名称和地址" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="工厂电话:">
              <el-input v-model="tracedata.Factory_input.Fac_contactNumber" placeholder="请输入工厂联系电话" />
            </el-form-item>
          </el-col>
        </el-row>
        </div>

        <!-- 商店信息 -->
        <div v-show="userType=='商店'">
          <div class="section-divider">
            <el-icon class="el-icon-shopping-bag-1"><ShoppingBag /></el-icon>
            <span>商店销售信息</span>
          </div>
          <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="存入时间:">
              <el-input v-model="tracedata.Shop_input.Sh_storeTime" placeholder="请输入商品入库时间" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="销售时间:">
              <el-input v-model="tracedata.Shop_input.Sh_sellTime" placeholder="请输入商品销售时间" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="商店名称:">
              <el-input v-model="tracedata.Shop_input.Sh_shopName" placeholder="请输入商店名称" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="商店位置:">
              <el-input v-model="tracedata.Shop_input.Sh_shopAddress" placeholder="请输入商店详细地址" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="商店电话:">
              <el-input v-model="tracedata.Shop_input.Sh_shopPhone" placeholder="请输入商店联系电话" />
            </el-form-item>
          </el-col>
        </el-row>
        </div>

        <!-- 图片上传（所有角色除消费者） -->
        <div v-show="userType != '消费者'">
          <div class="section-divider">
            <el-icon class="el-icon-picture-outline"><Picture /></el-icon>
            <span>附件上传</span>
          </div>
          <el-row :gutter="20">
          <el-col :span="24">
            <el-form-item label="上传图片:">
              <div class="upload-container">
                <!-- 图片列表展示 -->
                <div v-if="imageList.length > 0" class="image-list">
                  <div v-for="(image, index) in imageList" :key="index" class="image-item" @click="previewImage(index)">
                    <img :src="image.url" alt="预览图">
                    <div class="image-close" @click.stop="removeImage(index)">
                      <el-icon class="el-icon-close"><Close /></el-icon>
                    </div>
                    <div class="image-index">{{ index + 1 }}</div>
                    <div class="image-name">{{ image.name }}</div>
                  </div>
                  <!-- 添加更多按钮 -->
                  <el-upload
                    v-if="imageList.length < 9"
                    action="#"
                    class="add-more-upload"
                    :show-file-list="false"
                    :on-change="onImageSelected"
                    :before-upload="beforeUpload"
                    accept="image/*"
                    multiple
                  >
                    <div class="add-more-btn">
                      <el-icon class="el-icon-plus"><Plus /></el-icon>
                      <span>继续添加</span>
                    </div>
                  </el-upload>
                </div>

                <!-- 初始上传区域 -->
                <el-upload
                  v-else
                  action="#"
                  class="image-uploader"
                  :show-file-list="false"
                  :on-change="onImageSelected"
                  :before-upload="beforeUpload"
                  accept="image/*"
                  multiple
                >
                  <div class="upload-placeholder">
                    <el-icon class="el-icon-upload"><Upload /></el-icon>
                    <div class="upload-text">
                      <span class="primary-text">点击上传图片</span>
                      <span class="secondary-text">支持 JPG、PNG、GIF 格式，最多上传9张</span>
                    </div>
                  </div>
                </el-upload>

                <!-- 图片数量提示 -->
                <div v-if="imageList.length > 0" class="upload-tip">
                  <el-icon class="el-icon-info"><InfoFilled /></el-icon>
                  <span>已上传 {{ imageList.length }} 张图片，最多可上传 9 张</span>
                </div>
              </div>
            </el-form-item>
          </el-col>
        </el-row>
        </div>
      </el-form>

      <!-- 提交按钮区域 -->
      <div class="submit-area">
        <el-button
          v-show="userType != '消费者'"
          type="primary"
          size="large"
          icon="Upload"
          class="submit-btn"
          @click="submittracedata()"
        >
          提交上链
        </el-button>
        <div v-show="userType == '消费者'" class="consumer-tip">
          <el-icon class="el-icon-warning-outline"><Warning /></el-icon>
          <span>消费者没有权限录入信息，请使用溯源功能查询产品信息！</span>
        </div>
      </div>
    </el-card>

    <!-- 图片预览对话框 -->
    <el-dialog
      v-model="previewDialogVisible"
      width="80%"
      top="5vh"
      class="image-preview-dialog"
      append-to-body
    >
      <div class="preview-container">
        <img v-if="currentPreviewImage" :src="currentPreviewImage.url" alt="预览图">
        <div class="preview-info">
          <span class="preview-index">{{ currentPreviewIndex + 1 }} / {{ imageList.length }}</span>
          <span class="preview-name">{{ currentPreviewImage ? currentPreviewImage.name : '' }}</span>
        </div>
        <div class="preview-controls">
          <el-button
            icon="ArrowLeft"
            circle
            :disabled="currentPreviewIndex === 0"
            @click="prevImage"
          />
          <el-button
            icon="ArrowRight"
            circle
            :disabled="currentPreviewIndex === imageList.length - 1"
            @click="nextImage"
          />
        </div>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import { menuIcons } from '@/icons'
import { markRaw } from 'vue'
import { useUserStore } from '@/store/modules/user'

import { mapState } from 'pinia'
import { uplink } from '@/api/trace'

export default {
  name: 'Uplink',
  data() {
    return {
      menuIcons: markRaw(menuIcons),
      tracedata: {
        traceability_code: '',
        Farmer_input: {
          Fa_fruitName: '',
          Fa_origin: '',
          Fa_plantTime: '',
          Fa_pickingTime: '',
          Fa_farmerName: '',
          Fa_img: null
        },
        Factory_input: {
          Fac_productName: '',
          Fac_productionbatch: '',
          Fac_productionTime: '',
          Fac_factoryName: '',
          Fac_contactNumber: ''
        },
        Driver_input: {
          Dr_name: '',
          Dr_age: '',
          Dr_phone: '',
          Dr_carNumber: '',
          Dr_transport: ''
        },
        Quality_input: {
          Qa_reportID: '',
          Qa_result: '',
          Qa_inspector: '',
          Qa_agencyName: ''
        },
        Logistics_input: {
          DriverName: '',
          DriverPhone: '',
          VehicleNumber: '',
          DepartureTime: '',
          ArrivalTime: '',
          TransportRoute: '',
          Temperature: ''
        },
        Shop_input: {
          Sh_storeTime: '',
          Sh_sellTime: '',
          Sh_shopName: '',
          Sh_shopAddress: '',
          Sh_shopPhone: ''
        }
      },
      imageList: [], // 图片列表
      loading: false,
      previewDialogVisible: false,
      currentPreviewIndex: 0
    }
  },
  computed: {
    ...mapState(useUserStore, [
      'name',
      'userType'
    ]),
    currentPreviewImage() {
      return this.imageList[this.currentPreviewIndex]
    }
  },
  methods: {
    submittracedata() {
      console.log(this.tracedata)
      const loading = this.$loading({
        lock: true,
        text: '数据上链中...',
        
        background: 'rgba(0, 0, 0, 0.7)'
      })
      var formData = new FormData()
      formData.append('traceability_code', this.tracedata.traceability_code)
      
      // 添加多张图片（使用 files 字段名支持多文件）
      if (this.imageList.length > 0) {
        this.imageList.forEach((image, index) => {
          formData.append('files', image.file)
        })
      }
      // 根据不同的用户给arg1、arg2、arg3..赋值,
      switch (this.userType) {
        case '种植户':
          formData.append('arg1', this.tracedata.Farmer_input.Fa_fruitName)
          formData.append('arg2', this.tracedata.Farmer_input.Fa_origin)
          formData.append('arg3', this.tracedata.Farmer_input.Fa_plantTime)
          formData.append('arg4', this.tracedata.Farmer_input.Fa_pickingTime)
          formData.append('arg5', this.tracedata.Farmer_input.Fa_farmerName)
          break
        case '原材料质检机构':
          formData.append('arg1', this.tracedata.Quality_input.Qa_reportID)
          formData.append('arg2', this.tracedata.Quality_input.Qa_result)
          formData.append('arg3', this.tracedata.Quality_input.Qa_inspector)
          formData.append('arg4', this.tracedata.Quality_input.Qa_agencyName)
          formData.append('arg5', '')
          break
        case '工厂':
          formData.append('arg1', this.tracedata.Factory_input.Fac_productName)
          formData.append('arg2', this.tracedata.Factory_input.Fac_productionbatch)
          formData.append('arg3', this.tracedata.Factory_input.Fac_productionTime)
          formData.append('arg4', this.tracedata.Factory_input.Fac_factoryName)
          formData.append('arg5', this.tracedata.Factory_input.Fac_contactNumber)
          break
        case '物流':
          formData.append('arg1', this.tracedata.Logistics_input.DriverName)
          formData.append('arg2', this.tracedata.Logistics_input.DriverPhone)
          formData.append('arg3', this.tracedata.Logistics_input.VehicleNumber)
          formData.append('arg4', this.tracedata.Logistics_input.DepartureTime)
          formData.append('arg5', this.tracedata.Logistics_input.ArrivalTime)
          formData.append('arg6', this.tracedata.Logistics_input.TransportRoute)
          formData.append('arg7', this.tracedata.Logistics_input.Temperature)
          // arg8 是图片，由后端处理
          break
        case '商店':
          formData.append('arg1', this.tracedata.Shop_input.Sh_storeTime)
          formData.append('arg2', this.tracedata.Shop_input.Sh_sellTime)
          formData.append('arg3', this.tracedata.Shop_input.Sh_shopName)
          formData.append('arg4', this.tracedata.Shop_input.Sh_shopAddress)
          formData.append('arg5', this.tracedata.Shop_input.Sh_shopPhone)
          break
      }
      uplink(formData).then(res => {
        if (res.code === 200) {
          loading.close()
          this.$message({
            message: '上链成功，交易ID：' + res.txid + '\n溯源码：' + res.traceability_code,
            type: 'success'
          })
        } else {
          loading.close()
          this.$message({
            message: '上链失败',
            type: 'error'
          })
        }
      }).catch(err => {
        loading.close()
        console.log(err)
      })
    },
    onImageSelected(file) {
      // 检查图片数量限制
      if (this.imageList.length >= 9) {
        this.$message.warning('最多只能上传9张图片')
        return
      }

      // 检查文件大小（限制5MB）
      const isLt5M = file.size / 1024 / 1024 < 5
      if (!isLt5M) {
        this.$message.error('图片大小不能超过 5MB!')
        return
      }

      // 生成预览图并添加到列表
      const imageUrl = URL.createObjectURL(file.raw)
      this.imageList.push({
        file: file.raw,
        url: imageUrl,
        name: file.name
      })

      this.$message.success('图片添加成功')
    },
    beforeUpload() {
      // 禁止自动上传
      return false
    },
    removeImage(index) {
      this.$confirm('确定要删除这张图片吗？', '提示', {
        confirmButtonText: '确定',
        cancelButtonText: '取消',
        type: 'warning'
      }).then(() => {
        // 释放 URL 对象
        URL.revokeObjectURL(this.imageList[index].url)
        // 从列表中移除
        this.imageList.splice(index, 1)
        this.$message.success('删除成功')
      }).catch(() => {
        // 用户取消删除
      })
    },
    previewImage(index) {
      this.currentPreviewIndex = index
      this.previewDialogVisible = true
    },
    prevImage() {
      if (this.currentPreviewIndex > 0) {
        this.currentPreviewIndex--
      }
    },
    nextImage() {
      if (this.currentPreviewIndex < this.imageList.length - 1) {
        this.currentPreviewIndex++
      }
    },
    getRoleTagType(userType) {
      const typeMap = {
        '种植户': 'success',
        '工厂': 'warning',
        '物流': 'info',
        '商店': 'primary',
        '原材料质检机构': 'danger',
        '消费者': ''
      }
      return typeMap[userType] || ''
    },
    getFormIcon(userType) {
      const iconMap = {
        '种植户': 'el-icon-sunny',
        '工厂': 'el-icon-office-building',
        '物流': 'el-icon-truck',
        '商店': 'el-icon-shopping-bag-1',
        '原材料质检机构': 'el-icon-document-checked',
        '消费者': 'el-icon-shopping-cart-2'
      }
      return iconMap[userType] || 'el-icon-edit'
    },
    getFormTitle(userType) {
      if (userType === '消费者') {
        return '溯源信息查询'
      }
      return `${userType}信息录入`
    }
  }
}

</script>

<style lang="scss" scoped>
.uplink-container {
  padding: 24px;
  background: linear-gradient(135deg, #f0f9f0 0%, #e6f7e6 100%);
  min-height: calc(100vh - 50px);
}

/* 用户信息卡片 */
.user-info-card {
  margin-bottom: 24px;
  border-radius: 12px;
  background: linear-gradient(135deg, #52c41a 0%, #73d13d 100%);
  border: none;
  overflow: hidden;

  :deep(.el-card__body) {
    padding: 0;
  }
}

.user-info-content {
  display: flex;
  align-items: center;
  padding: 20px 30px;
  background: rgba(255, 255, 255, 0.95);
  backdrop-filter: blur(10px);
}

.user-avatar {
  width: 60px;
  height: 60px;
  border-radius: 50%;
  background: linear-gradient(135deg, #52c41a 0%, #73d13d 100%);
  display: flex;
  align-items: center;
  justify-content: center;
  margin-right: 20px;
  box-shadow: 0 4px 12px rgba(82, 196, 26, 0.4);

  i {
    font-size: 38px;
    color: white;
  }
}

.user-details {
  flex: 1;
  display: flex;
  gap: 40px;
}

.user-name,
.user-role {
  display: flex;
  align-items: center;
  gap: 10px;

  .label {
    font-size: 20px;
    color: #606266;
    font-weight: 500;
  }

  .value {
    font-size: 22px;
    color: #303133;
    font-weight: 600;
  }
}

/* 表单卡片 */
.form-card {
  border-radius: 12px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.12);
  border: none;

  :deep(.el-card__header) {
    background: linear-gradient(135deg, #f6ffed 0%, #e7f7e0 100%);
    border-bottom: 2px solid #52c41a;
    padding: 20px 30px;
  }

  :deep(.el-card__body) {
    padding: 30px;
  }
}

.form-header {
  display: flex;
  align-items: center;
  gap: 12px;
}

.form-icon {
  font-size: 30px;
  color: #52c41a;
}

.form-title {
  font-size: 26px;
  font-weight: 600;
  color: #303133;
}

/* 分组标题 */
.section-divider {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 16px 0;
  margin-bottom: 20px;
  border-bottom: 2px solid #52c41a;
  color: #303133;
  font-size: 22px;
  font-weight: 600;

  i {
    font-size: 26px;
    color: #52c41a;
  }
}

/* 表单布局 */
.form-layout {
  :deep(.el-form-item) {
    margin-bottom: 24px;
    transition: all 0.3s ease;

    &:hover {
      transform: translateX(5px);
    }
  }

  :deep(.el-form-item__label) {
    font-weight: 500;
    color: #606266;
    font-size: 20px;
  }

  :deep(.el-input) {
    width: 100%;

    .el-input__inner {
      border-radius: 8px;
      border: 1px solid #d9f7be;
      font-size: 20px;
      transition: all 0.3s ease;

      &:focus {
        border-color: #52c41a;
        box-shadow: 0 0 0 2px rgba(82, 196, 26, 0.2);
      }
    }
  }

  :deep(.el-select) {
    width: 100%;

    .el-input__inner {
      border-radius: 8px;
    }
  }
}

/* 图片上传区域 */
.upload-container {
  width: 100%;
}

/* 图片列表展示 */
.image-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 16px;
  margin-bottom: 16px;
}

.image-item {
  position: relative;
  width: 100%;
  height: 180px;
  border-radius: 12px;
  overflow: hidden;
  border: 2px solid #e4e7ed;
  transition: all 0.3s ease;
  background: #fafafa;

  &:hover {
    border-color: #52c41a;
    box-shadow: 0 4px 12px rgba(82, 196, 26, 0.3);
    transform: translateY(-2px);

    .image-close {
      opacity: 1;
    }
  }

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .image-close {
    position: absolute;
    top: 4px;
    right: 4px;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: rgba(255, 77, 79, 0.9);
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    opacity: 0;
    transition: all 0.3s ease;
    z-index: 10;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.3);

    i {
      color: white;
      font-size: 20px;
      font-weight: bold;
    }

    &:hover {
      background: rgba(255, 77, 79, 1);
      transform: scale(1.15);
      box-shadow: 0 4px 12px rgba(0, 0, 0, 0.5);
    }
  }

  .image-index {
    position: absolute;
    bottom: 8px;
    left: 8px;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: linear-gradient(135deg, #52c41a 0%, #73d13d 100%);
    color: white;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 18px;
    font-weight: 600;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
  }

  .image-name {
    position: absolute;
    bottom: 0;
    left: 0;
    right: 0;
    padding: 8px;
    background: linear-gradient(to top, rgba(0, 0, 0, 0.7), transparent);
    color: white;
    font-size: 18px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    padding-left: 44px;
  }
}

/* 继续添加按钮 */
.add-more-upload {
  :deep(.el-upload) {
    width: 100%;
    height: 180px;
  }
}

.add-more-btn {
  width: 100%;
  height: 180px;
  border: 2px dashed #d9d9d9;
  border-radius: 12px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: all 0.3s ease;
  background: #fafafa;

  &:hover {
    border-color: #52c41a;
    background: #f6ffed;
  }

  i {
    font-size: 38px;
    color: #909399;
    margin-bottom: 8px;
  }

  span {
    font-size: 19px;
    color: #606266;
    font-weight: 500;
  }
}

/* 初始上传区域 */
.image-uploader {
  width: 100%;

  :deep(.el-upload) {
    width: 100%;
    border: 2px dashed #d9d9d9;
    border-radius: 12px;
    cursor: pointer;
    position: relative;
    overflow: hidden;
    transition: all 0.3s ease;

    &:hover {
      border-color: #52c41a;
      background: #f6ffed;
    }
  }
}

.upload-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 60px 20px;
  background: #fafafa;

  i {
    font-size: 54px;
    color: #c0c4cc;
    margin-bottom: 16px;
  }

  .upload-text {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;

    .primary-text {
      font-size: 20px;
      color: #606266;
      font-weight: 500;
    }

    .secondary-text {
      font-size: 18px;
      color: #909399;
    }
  }
}

/* 上传提示 */
.upload-tip {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 16px;
  background: #e8f4fd;
  border-radius: 8px;
  color: #409eff;
  font-size: 19px;

  i {
    font-size: 22px;
  }
}

/* 提交按钮区域 */
.submit-area {
  margin-top: 40px;
  padding-top: 30px;
  border-top: 1px solid #ebeef5;
  text-align: center;
}

.submit-btn {
  min-width: 200px;
  height: 52px;
  font-size: 22px;
  border-radius: 24px;
  background: linear-gradient(135deg, #52c41a 0%, #73d13d 100%);
  border: none;
  box-shadow: 0 4px 12px rgba(82, 196, 26, 0.4);
  transition: all 0.3s ease;

  &:hover {
    transform: translateY(-2px);
    box-shadow: 0 6px 16px rgba(82, 196, 26, 0.6);
  }

  &:active {
    transform: translateY(0);
  }
}

.consumer-tip {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 16px 24px;
  background: #fff3e0;
  border-radius: 8px;
  color: #e65100;
  font-size: 20px;
  max-width: 600px;
  margin: 0 auto;

  i {
    font-size: 26px;
  }

  span {
    font-weight: 500;
  }
}

/* 图片预览对话框 */
:deep(.image-preview-dialog) {
  background: rgba(0, 0, 0, 0.95);
  border-radius: 8px;

  .el-dialog__header {
    display: none;
  }

  .el-dialog__body {
    padding: 0;
  }
}

.preview-container {
  position: relative;
  width: 100%;
  height: 80vh;
  display: flex;
  align-items: center;
  justify-content: center;

  img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }

  .preview-info {
    position: absolute;
    bottom: 20px;
    left: 50%;
    transform: translateX(-50%);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    background: rgba(0, 0, 0, 0.7);
    padding: 12px 24px;
    border-radius: 8px;
    color: white;

    .preview-index {
      font-size: 22px;
      font-weight: 600;
    }

    .preview-name {
      font-size: 19px;
      color: #e0e0e0;
    }
  }

  .preview-controls {
    position: absolute;
    top: 50%;
    left: 0;
    right: 0;
    transform: translateY(-50%);
    display: flex;
    justify-content: space-between;
    padding: 0 20px;
    pointer-events: none;

    .el-button {
      pointer-events: all;
      background: rgba(255, 255, 255, 0.9);
      
      &:hover:not(:disabled) {
        background: white;
      }
    }
  }
}

/* 响应式设计 */
@media (max-width: 768px) {
  .user-details {
    flex-direction: column;
    gap: 12px;
  }

  .form-layout {
    :deep(.el-col) {
      width: 100% !important;
    }
  }

  .image-list {
    grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  }

  .image-item {
    height: 120px;
  }
}
</style>
