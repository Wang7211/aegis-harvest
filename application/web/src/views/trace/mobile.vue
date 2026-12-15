<template>
  <div class="mobile-trace-page">
    <!-- 页面头部 -->
    <div class="page-header">
      <div class="header-bg"></div>
      <div class="header-content">
        <div class="logo-area">
          <img src="@/assets/logo/logo.png" alt="Logo" class="logo" />
        </div>
        <h1 class="page-title">AegisHarvest</h1>
      </div>
    </div>

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-container">
      <i class="el-icon-loading loading-icon"></i>
      <p>正在查询溯源信息...</p>
    </div>

    <!-- 无数据状态 -->
    <div v-else-if="!traceData" class="no-data-container">
      <i class="el-icon-warning-outline"></i>
      <p>未找到该溯源码对应的产品信息</p>
      <p class="trace-code">溯源码: {{ traceabilityCode }}</p>
    </div>

    <!-- 溯源信息展示 -->
    <div v-else class="trace-content">
      <!-- 产品概览卡片 -->
      <div class="product-overview">
        <div class="product-badge">
          <i class="el-icon-success"></i>
          <span>已验证</span>
        </div>
        <h2 class="product-name">{{ traceData.farmer_input.fa_fruitName }}</h2>
        <p class="product-code">溯源码: {{ traceData.traceability_code }}</p>
        <div class="product-tags">
          <span class="tag origin">
            <i class="el-icon-location-outline"></i>
            {{ traceData.farmer_input.fa_origin }}
          </span>
          <span class="tag quality" :class="traceData.quality_input.qa_result === '合格' ? 'pass' : 'fail'">
            <i class="el-icon-medal"></i>
            {{ traceData.quality_input.qa_result }}
          </span>
        </div>
      </div>

      <!-- 溯源时间轴 -->
      <div class="timeline-section">
        <h3 class="section-title">
          <i class="el-icon-time"></i>
          溯源信息
        </h3>
        
        <div class="timeline">
          <!-- 种植环节 -->
          <div class="timeline-item" :class="{ expanded: expandedSections.includes('farmer') }">
            <div class="timeline-dot farmer"></div>
            <div class="timeline-card" @click="toggleSection('farmer')">
              <div class="card-header">
                <div class="header-left">
                  <i class="el-icon-apple"></i>
                  <span class="step-title">种植信息</span>
                </div>
                <div class="header-right">
                  <span class="step-time">{{ traceData.farmer_input.fa_plantTime }}</span>
                  <el-icon><ArrowUp v-if="expandedSections.includes('farmer')" /><ArrowDown v-else /></el-icon>
                </div>
              </div>
              
              <div v-if="expandedSections.includes('farmer')" class="card-content">
                <div class="info-item">
                  <span class="label">种植户:</span>
                  <span class="value">{{ traceData.farmer_input.fa_farmerName }}</span>
                </div>
                <div class="info-item">
                  <span class="label">种植时间:</span>
                  <span class="value">{{ traceData.farmer_input.fa_plantTime }}</span>
                </div>
                <div class="info-item">
                  <span class="label">采摘时间:</span>
                  <span class="value">{{ traceData.farmer_input.fa_pickingTime }}</span>
                </div>
                <div class="info-item">
                  <span class="label">产地:</span>
                  <span class="value">{{ traceData.farmer_input.fa_origin }}</span>
                </div>
                <div v-if="traceData.farmer_input.fa_img" class="info-item image-item">
                  <span class="label">原材料图片:</span>
                  <div class="image-gallery">
                    <el-image
                      v-for="(img, idx) in parseImages(traceData.farmer_input.fa_img)"
                      :key="idx"
                      class="info-image"
                      :src="`${baseApi}getImg/${img}`"
                      fit="cover"
                      preview-teleported :preview-src-list="getImageUrls(traceData.farmer_input.fa_img)"
                    />
                  </div>
                </div>
                <div class="blockchain-info">
                  <div class="bc-label">
                    <i class="el-icon-connection"></i>
                    区块链存证
                  </div>
                  <div class="bc-txid">{{ traceData.farmer_input.fa_txid }}</div>
                  <div class="bc-time">{{ traceData.farmer_input.fa_timestamp }}</div>
                </div>
              </div>
            </div>
          </div>

          <!-- 质检环节 -->
          <div class="timeline-item" :class="{ expanded: expandedSections.includes('quality') }">
            <div class="timeline-dot quality"></div>
            <div class="timeline-card" @click="toggleSection('quality')">
              <div class="card-header">
                <div class="header-left">
                  <i class="el-icon-medal"></i>
                  <span class="step-title">质检信息</span>
                </div>
                <div class="header-right">
                  <span class="step-status" :class="traceData.quality_input.qa_result === '合格' ? 'pass' : 'fail'">
                    {{ traceData.quality_input.qa_result }}
                  </span>
                  <el-icon><ArrowUp v-if="expandedSections.includes('quality')" /><ArrowDown v-else /></el-icon>
                </div>
              </div>
              
              <div v-if="expandedSections.includes('quality')" class="card-content">
                <div class="info-item">
                  <span class="label">报告ID:</span>
                  <span class="value">{{ traceData.quality_input.qa_reportID }}</span>
                </div>
                <div class="info-item">
                  <span class="label">检测结果:</span>
                  <span class="value" :class="traceData.quality_input.qa_result === '合格' ? 'text-pass' : 'text-fail'">
                    {{ traceData.quality_input.qa_result }}
                  </span>
                </div>
                <div class="info-item">
                  <span class="label">检验员:</span>
                  <span class="value">{{ traceData.quality_input.qa_inspector }}</span>
                </div>
                <div class="info-item">
                  <span class="label">质检机构:</span>
                  <span class="value">{{ traceData.quality_input.qa_agencyName }}</span>
                </div>
                <div v-if="traceData.quality_input.qa_img" class="info-item image-item">
                  <span class="label">质检报告:</span>
                  <div class="image-gallery">
                    <el-image
                      v-for="(img, idx) in parseImages(traceData.quality_input.qa_img)"
                      :key="idx"
                      class="info-image"
                      :src="`${baseApi}getImg/${img}`"
                      fit="cover"
                      preview-teleported :preview-src-list="getImageUrls(traceData.quality_input.qa_img)"
                    />
                  </div>
                </div>
                <div class="blockchain-info">
                  <div class="bc-label">
                    <i class="el-icon-connection"></i>
                    区块链存证
                  </div>
                  <div class="bc-txid">{{ traceData.quality_input.qa_txid }}</div>
                  <div class="bc-time">{{ traceData.quality_input.qa_timestamp }}</div>
                </div>
              </div>
            </div>
          </div>

          <!-- 加工环节 -->
          <div class="timeline-item" :class="{ expanded: expandedSections.includes('factory') }">
            <div class="timeline-dot factory"></div>
            <div class="timeline-card" @click="toggleSection('factory')">
              <div class="card-header">
                <div class="header-left">
                  <i class="el-icon-office-building"></i>
                  <span class="step-title">加工信息</span>
                </div>
                <div class="header-right">
                  <span class="step-time">{{ traceData.factory_input.fac_productionTime }}</span>
                  <el-icon><ArrowUp v-if="expandedSections.includes('factory')" /><ArrowDown v-else /></el-icon>
                </div>
              </div>
              
              <div v-if="expandedSections.includes('factory')" class="card-content">
                <div class="info-item">
                  <span class="label">商品名称:</span>
                  <span class="value">{{ traceData.factory_input.fac_productName }}</span>
                </div>
                <div class="info-item">
                  <span class="label">生产批次:</span>
                  <span class="value">{{ traceData.factory_input.fac_productionbatch }}</span>
                </div>
                <div class="info-item">
                  <span class="label">生产时间:</span>
                  <span class="value">{{ traceData.factory_input.fac_productionTime }}</span>
                </div>
                <div class="info-item">
                  <span class="label">工厂信息:</span>
                  <span class="value">{{ traceData.factory_input.fac_factoryName }}</span>
                </div>
                <div class="info-item">
                  <span class="label">联系电话:</span>
                  <span class="value">{{ traceData.factory_input.fac_contactNumber }}</span>
                </div>
                <div v-if="traceData.factory_input.fac_img" class="info-item image-item">
                  <span class="label">加工图片:</span>
                  <div class="image-gallery">
                    <el-image
                      v-for="(img, idx) in parseImages(traceData.factory_input.fac_img)"
                      :key="idx"
                      class="info-image"
                      :src="`${baseApi}getImg/${img}`"
                      fit="cover"
                      preview-teleported :preview-src-list="getImageUrls(traceData.factory_input.fac_img)"
                    />
                  </div>
                </div>
                <div class="blockchain-info">
                  <div class="bc-label">
                    <i class="el-icon-connection"></i>
                    区块链存证
                  </div>
                  <div class="bc-txid">{{ traceData.factory_input.fac_txid }}</div>
                  <div class="bc-time">{{ traceData.factory_input.fac_timestamp }}</div>
                </div>
              </div>
            </div>
          </div>

          <!-- 物流环节 -->
          <div class="timeline-item" :class="{ expanded: expandedSections.includes('logistics') }">
            <div class="timeline-dot logistics"></div>
            <div class="timeline-card" @click="toggleSection('logistics')">
              <div class="card-header">
                <div class="header-left">
                  <i class="el-icon-truck"></i>
                  <span class="step-title">物流信息</span>
                </div>
                <div class="header-right">
                  <span class="step-time">{{ traceData.logistics_input.departureTime }}</span>
                  <el-icon><ArrowUp v-if="expandedSections.includes('logistics')" /><ArrowDown v-else /></el-icon>
                </div>
              </div>
              
              <div v-if="expandedSections.includes('logistics')" class="card-content">
                <div class="info-item">
                  <span class="label">司机姓名:</span>
                  <span class="value">{{ traceData.logistics_input.driverName }}</span>
                </div>
                <div class="info-item">
                  <span class="label">联系电话:</span>
                  <span class="value">{{ traceData.logistics_input.driverPhone }}</span>
                </div>
                <div class="info-item">
                  <span class="label">车牌号:</span>
                  <span class="value">{{ traceData.logistics_input.vehicleNumber }}</span>
                </div>
                <div class="info-item">
                  <span class="label">发货时间:</span>
                  <span class="value">{{ traceData.logistics_input.departureTime }}</span>
                </div>
                <div class="info-item">
                  <span class="label">到货时间:</span>
                  <span class="value">{{ traceData.logistics_input.arrivalTime }}</span>
                </div>
                <div class="info-item">
                  <span class="label">运输路线:</span>
                  <span class="value">{{ traceData.logistics_input.transportRoute }}</span>
                </div>
                <div class="info-item">
                  <span class="label">运输温度:</span>
                  <span class="value">{{ traceData.logistics_input.temperature }}</span>
                </div>
                <div v-if="traceData.logistics_input.img" class="info-item image-item">
                  <span class="label">运输图片:</span>
                  <div class="image-gallery">
                    <el-image
                      v-for="(img, idx) in parseImages(traceData.logistics_input.img)"
                      :key="idx"
                      class="info-image"
                      :src="`${baseApi}getImg/${img}`"
                      fit="cover"
                      preview-teleported :preview-src-list="getImageUrls(traceData.logistics_input.img)"
                    />
                  </div>
                </div>
                <div class="blockchain-info">
                  <div class="bc-label">
                    <i class="el-icon-connection"></i>
                    区块链存证
                  </div>
                  <div class="bc-txid">{{ traceData.logistics_input.txid }}</div>
                  <div class="bc-time">{{ traceData.logistics_input.timestamp }}</div>
                </div>
              </div>
            </div>
          </div>

          <!-- 销售环节 -->
          <div class="timeline-item" :class="{ expanded: expandedSections.includes('shop') }">
            <div class="timeline-dot shop"></div>
            <div class="timeline-card" @click="toggleSection('shop')">
              <div class="card-header">
                <div class="header-left">
                  <i class="el-icon-shopping-bag-2"></i>
                  <span class="step-title">销售信息</span>
                </div>
                <div class="header-right">
                  <span class="step-time">{{ traceData.shop_input.sh_sellTime }}</span>
                  <el-icon><ArrowUp v-if="expandedSections.includes('shop')" /><ArrowDown v-else /></el-icon>
                </div>
              </div>
              
              <div v-if="expandedSections.includes('shop')" class="card-content">
                <div class="info-item">
                  <span class="label">入库时间:</span>
                  <span class="value">{{ traceData.shop_input.sh_storeTime }}</span>
                </div>
                <div class="info-item">
                  <span class="label">销售时间:</span>
                  <span class="value">{{ traceData.shop_input.sh_sellTime }}</span>
                </div>
                <div class="info-item">
                  <span class="label">商店名称:</span>
                  <span class="value">{{ traceData.shop_input.sh_shopName }}</span>
                </div>
                <div class="info-item">
                  <span class="label">商店地址:</span>
                  <span class="value">{{ traceData.shop_input.sh_shopAddress }}</span>
                </div>
                <div class="info-item">
                  <span class="label">联系电话:</span>
                  <span class="value">{{ traceData.shop_input.sh_shopPhone }}</span>
                </div>
                <div v-if="traceData.shop_input.sh_img" class="info-item image-item">
                  <span class="label">销售图片:</span>
                  <div class="image-gallery">
                    <el-image
                      v-for="(img, idx) in parseImages(traceData.shop_input.sh_img)"
                      :key="idx"
                      class="info-image"
                      :src="`${baseApi}getImg/${img}`"
                      fit="cover"
                      preview-teleported :preview-src-list="getImageUrls(traceData.shop_input.sh_img)"
                    />
                  </div>
                </div>
                <div class="blockchain-info">
                  <div class="bc-label">
                    <i class="el-icon-connection"></i>
                    区块链存证
                  </div>
                  <div class="bc-txid">{{ traceData.shop_input.sh_txid }}</div>
                  <div class="bc-time">{{ traceData.shop_input.sh_timestamp }}</div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 页脚 -->
      <div class="page-footer">
        <p>
          <i class="el-icon-connection"></i>
          数据由区块链技术保障，不可篡改
        </p>
        <p class="copyright">AegisHarvest © {{ new Date().getFullYear() }}</p>
      </div>
    </div>
  </div>
</template>

<script>
import { apiBase } from '@/utils/config'

import { getFruitInfo } from '@/api/trace'

export default {
  name: 'MobileTrace',
  data() {
    return {
      loading: true,
      traceData: null,
      traceabilityCode: '',
      expandedSections: ['farmer'], // 默认展开第一个
      baseApi: apiBase
    }
  },
  created() {
    this.traceabilityCode = this.$route.params.traceability_code
    this.fetchTraceData()
  },
  methods: {
    async fetchTraceData() {
      try {
        const formData = new FormData()
        formData.append('traceability_code', this.traceabilityCode)
        const res = await getFruitInfo(formData)
        if (res.code === 200) {
          this.traceData = JSON.parse(res.data)
        }
      } catch (error) {
        console.error('查询失败:', error)
      } finally {
        this.loading = false
      }
    },
    toggleSection(section) {
      const index = this.expandedSections.indexOf(section)
      if (index > -1) {
        this.expandedSections.splice(index, 1)
      } else {
        this.expandedSections.push(section)
      }
    },
    // 解析图片字符串为数组（支持逗号分隔的多图片）
    parseImages(imgStr) {
      if (!imgStr) return []
      return imgStr.split(',').map(img => img.trim()).filter(img => img)
    },
    // 获取图片完整URL列表（用于预览）
    getImageUrls(imgStr) {
      return this.parseImages(imgStr).map(img => `${this.baseApi}getImg/${img}`)
    }
  }
}
</script>

<style lang="scss" scoped>
.mobile-trace-page {
  min-height: 100vh;
  background: #f5f5f5;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
  overflow-y: scroll;
  -webkit-overflow-scrolling: touch;
  padding-bottom: 20px;
}

// 页面头部
.page-header {
  position: relative;
  padding: 40px 20px 30px;
  color: #ffffff65;
  text-align: center;
  overflow: hidden;
  
  .header-bg {
    position: absolute;
    top: 0;
    left: 0;
    right: 0;
    bottom: 0;
    background: linear-gradient(135deg, #52c41a 0%, #237804 100%);
    
    &::after {
      content: '';
      position: absolute;
      bottom: -50%;
      left: -10%;
      right: -10%;
      height: 100%;
      background: #f5f5f5;
      border-radius: 50%;
    }
  }
  
  .header-content {
    position: relative;
    z-index: 1;
  }
  
  .logo-area {
    margin-bottom: 12px;
    
    .logo {
      width: 60px;
      height: 60px;
      border-radius: 12px;
      box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
    }
  }
  
  .page-title {
    font-size: 30px;
    font-weight: 600;
    margin: 0 0 6px;
    color: #fff;
    text-shadow: 0 2px 4px rgba(0, 0, 0, 0.2);
  }
}

// 加载状态
.loading-container {
  text-align: center;
  padding: 60px 20px;
  color: #52c41a;
  
  .loading-icon {
    font-size: 48px;
    animation: spin 1s linear infinite;
  }
  
  p {
    margin-top: 16px;
    font-size: 21px;
  }
}

@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}

// 无数据状态
.no-data-container {
  text-align: center;
  padding: 60px 20px;
  color: #8c8c8c;
  
  i {
    font-size: 56px;
    color: #faad14;
    margin-bottom: 16px;
    display: block;
  }
  
  p {
    margin: 0 0 8px;
    font-size: 21px;
  }
  
  .trace-code {
    font-size: 18px;
    color: #bfbfbf;
    font-family: 'Courier New', monospace;
  }
}

// 溯源内容
.trace-content {
  padding: 0 16px 20px;
  margin-top: -20px;
  position: relative;
  z-index: 1;
}

// 产品概览卡片
.product-overview {
  background: #fff;
  border-radius: 16px;
  padding: 20px;
  text-align: center;
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.08);
  margin-bottom: 20px;
  
  .product-badge {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    background: linear-gradient(135deg, #52c41a 0%, #73d13d 100%);
    color: #fff;
    padding: 4px 12px;
    border-radius: 20px;
    font-size: 18px;
    font-weight: 500;
    margin-bottom: 12px;
    
    i {
      font-size: 20px;
    }
  }
  
  .product-name {
    font-size: 30px;
    font-weight: 600;
    color: #262626;
    margin: 0 0 8px;
  }
  
  .product-code {
    font-size: 18px;
    color: #8c8c8c;
    font-family: 'Courier New', monospace;
    margin: 0 0 16px;
    word-break: break-all;
  }
  
  .product-tags {
    display: flex;
    justify-content: center;
    gap: 12px;
    flex-wrap: wrap;
    
    .tag {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      padding: 6px 12px;
      border-radius: 6px;
      font-size: 19px;
      
      i {
        font-size: 20px;
      }
      
      &.origin {
        background: #e6f7ff;
        color: #1890ff;
      }
      
      &.quality {
        &.pass {
          background: #f6ffed;
          color: #52c41a;
        }
        
        &.fail {
          background: #fff1f0;
          color: #f5222d;
        }
      }
    }
  }
}

// 时间轴区域
.timeline-section {
  .section-title {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 22px;
    font-weight: 600;
    color: #262626;
    margin: 0 0 16px;
    padding-left: 4px;
    
    i {
      color: #52c41a;
      font-size: 24px;
    }
  }
}

// 时间轴
.timeline {
  position: relative;
  padding-left: 24px;
  
  &::before {
    content: '';
    position: absolute;
    left: 7px;
    top: 8px;
    bottom: 8px;
    width: 2px;
    background: linear-gradient(to bottom, #52c41a, #fa8c16, #1890ff, #722ed1, #eb2f96);
    border-radius: 1px;
  }
}

.timeline-item {
  position: relative;
  margin-bottom: 12px;
  
  &:last-child {
    margin-bottom: 0;
  }
}

.timeline-dot {
  position: absolute;
  left: -24px;
  top: 14px;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 3px solid #fff;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.15);
  z-index: 1;
  
  &.farmer { background: #52c41a; }
  &.quality { background: #fa8c16; }
  &.factory { background: #1890ff; }
  &.logistics { background: #722ed1; }
  &.shop { background: #eb2f96; }
}

.timeline-card {
  background: #fff;
  border-radius: 12px;
  overflow: hidden;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
  transition: box-shadow 0.3s;
  
  &:active {
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.1);
  }
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 14px 16px;
  cursor: pointer;
  
  .header-left {
    display: flex;
    align-items: center;
    gap: 8px;
    
    i {
      font-size: 24px;
      color: #52c41a;
    }
    
    .step-title {
      font-size: 21px;
      font-weight: 600;
      color: #262626;
    }
  }
  
  .header-right {
    display: flex;
    align-items: center;
    gap: 8px;
    
    .step-time {
      font-size: 18px;
      color: #8c8c8c;
    }
    
    .step-status {
      font-size: 18px;
      padding: 2px 8px;
      border-radius: 4px;
      font-weight: 500;
      
      &.pass {
        background: #f6ffed;
        color: #52c41a;
      }
      
      &.fail {
        background: #fff1f0;
        color: #f5222d;
      }
    }
    
    > i {
      font-size: 20px;
      color: #bfbfbf;
      transition: transform 0.3s;
    }
  }
}

.card-content {
  padding: 0 16px 16px;
  border-top: 1px solid #f0f0f0;
  padding-top: 16px;
  animation: fadeIn 0.3s ease;
}

@keyframes fadeIn {
  from {
    opacity: 0;
    transform: translateY(-10px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.info-item {
  display: flex;
  flex-wrap: wrap;
  margin-bottom: 10px;
  
  &:last-child {
    margin-bottom: 0;
  }
  
  &.image-item {
    flex-direction: column;
    
    .label {
      margin-bottom: 8px;
    }
  }
  
  .label {
    color: #8c8c8c;
    font-size: 19px;
    flex-shrink: 0;
    margin-right: 4px;
  }
  
  .value {
    color: #262626;
    font-size: 19px;
    word-break: break-all;
    
    &.text-pass {
      color: #52c41a;
      font-weight: 500;
    }
    
    &.text-fail {
      color: #f5222d;
      font-weight: 500;
    }
  }
}

.image-gallery {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.info-image {
  width: 100px;
  height: 100px;
  border-radius: 8px;
  border: 1px solid #d9f7be;
}

.blockchain-info {
  margin-top: 12px;
  padding: 12px;
  background: #f6ffed;
  border-radius: 8px;
  border: 1px dashed #b7eb8f;
  
  .bc-label {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 14px;
    color: #52c41a;
    font-weight: 500;
    margin-bottom: 8px;
    
    i {
      font-size: 16px;
    }
  }
  
  .bc-txid {
    font-size: 12px;
    color: #595959;
    font-family: 'Courier New', monospace;
    word-break: break-all;
    line-height: 1.5;
    margin-bottom: 4px;
  }
  
  .bc-time {
    font-size: 13px;
    color: #8c8c8c;
  }
}

// 页脚
.page-footer {
  text-align: center;
  padding: 24px 16px;
  color: #8c8c8c;
  
  p {
    margin: 0 0 8px;
    font-size: 14px;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    
    i {
      color: #52c41a;
    }
    
    &.copyright {
      font-size: 13px;
      color: #bfbfbf;
    }
  }
}
</style>

<style lang="scss">
// 全局样式覆盖，确保移动端页面可以滚动
html, body {
  height: auto !important;
  overflow: auto !important;
}
#app {
  height: auto !important;
  overflow: visible !important;
}
</style>
