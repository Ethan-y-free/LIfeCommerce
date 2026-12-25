// cmd/seed 写入本地演示数据：管理员/普通用户、分类、商品、优惠券。
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/Ethan-y-free/shop-go/internal/coupon"
	"github.com/Ethan-y-free/shop-go/internal/product"
	"github.com/Ethan-y-free/shop-go/internal/user"
	"github.com/Ethan-y-free/shop-go/pkg/config"
	"github.com/Ethan-y-free/shop-go/pkg/database"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	rawDB, err := database.Open(cfg)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer func() { _ = database.Close(rawDB) }()
	db := rawDB.Session(&gorm.Session{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})

	if err := seedUsers(db); err != nil {
		log.Fatalf("seed users: %v", err)
	}
	catIDs, err := seedCategories(db)
	if err != nil {
		log.Fatalf("seed categories: %v", err)
	}
	if err := seedProducts(db, catIDs); err != nil {
		log.Fatalf("seed products: %v", err)
	}
	if err := seedCoupons(db); err != nil {
		log.Fatalf("seed coupons: %v", err)
	}

	fmt.Println("seed done")
	fmt.Println("admin: admin@lifeshop.local / Admin@123456")
	fmt.Println("demo : demo@lifeshop.local / Demo@123456")
	fmt.Println("coupons: WELCOME10 (满50减10), SAVE20 (满200减20), SAVE10P (9折券)")
}

func seedUsers(db *gorm.DB) error {
	users := []struct {
		email, password, nickname, role string
	}{
		{"admin@lifeshop.local", "Admin@123456", "管理员", user.RoleAdmin},
		{"demo@lifeshop.local", "Demo@123456", "体验用户", user.RoleUser},
	}
	for _, seed := range users {
		hash, err := bcrypt.GenerateFromPassword([]byte(seed.password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		var existing user.User
		err = db.Where("email = ?", seed.email).First(&existing).Error
		if err == nil {
			// 演示账号允许重复执行 seed：确保角色与密码保持可用
			if err := db.Model(&existing).Updates(map[string]any{
				"password_hash": string(hash),
				"nickname":      seed.nickname,
				"role":          seed.role,
				"status":        user.StatusActive,
			}).Error; err != nil {
				return err
			}
			continue
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		u := &user.User{
			Email:        seed.email,
			PasswordHash: string(hash),
			Nickname:     seed.nickname,
			Role:         seed.role,
			Status:       user.StatusActive,
		}
		if err := db.Create(u).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedCategories(db *gorm.DB) (map[string]int64, error) {
	names := []string{"手机数码", "电脑办公", "家用电器", "服饰鞋包", "食品生鲜", "运动户外"}
	ids := make(map[string]int64, len(names))
	for i, name := range names {
		var c product.Category
		err := db.Where("name = ?", name).First(&c).Error
		if err == gorm.ErrRecordNotFound {
			c = product.Category{Name: name, Sort: i + 1, Status: product.StatusOnSale}
			if err := db.Create(&c).Error; err != nil {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		}
		ids[name] = c.ID
	}
	return ids, nil
}

func seedProducts(db *gorm.DB, catIDs map[string]int64) error {
	type seedProduct struct {
		category, name, desc, image string
		price                       int64
		stock                       int
	}
	list := []seedProduct{
		{"手机数码", "旗舰智能手机 12GB+256GB", "高性能处理器，全天候续航，支持 5G 双卡。", "https://picsum.photos/seed/phone1/640/480", 329900, 50},
		{"手机数码", "无线降噪耳机 Pro", "主动降噪，长续航，低延迟游戏模式。", "https://picsum.photos/seed/earbuds/640/480", 79900, 80},
		{"手机数码", "智能手表 运动版", "心率血氧监测，多运动模式，5ATM 防水。", "https://picsum.photos/seed/watch/640/480", 99900, 60},
		{"电脑办公", "轻薄笔记本 14 英寸", "高色域屏幕，轻至 1.2kg，长续航办公本。", "https://picsum.photos/seed/laptop/640/480", 459900, 30},
		{"电脑办公", "机械键盘 87 键", "热插拔轴体，RGB 背光，铝合金外壳。", "https://picsum.photos/seed/keyboard/640/480", 29900, 100},
		{"电脑办公", "4K 显示器 27 英寸", "IPS 广色域，Type-C 反向供电，低蓝光护眼。", "https://picsum.photos/seed/monitor/640/480", 159900, 40},
		{"家用电器", "变频空调 1.5 匹", "新一级能效，静音运行，智能远程控制。", "https://picsum.photos/seed/ac/640/480", 269900, 20},
		{"家用电器", "扫地机器人", "激光导航，自动集尘，扫拖一体。", "https://picsum.photos/seed/robot/640/480", 189900, 25},
		{"家用电器", "智能空气炸锅 5L", "可视窗口，无油低脂，预设多种菜单。", "https://picsum.photos/seed/airfryer/640/480", 39900, 70},
		{"服饰鞋包", "纯棉连帽卫衣", "重磅纯棉，宽松版型，秋冬百搭。", "https://picsum.photos/seed/hoodie/640/480", 19900, 120},
		{"服饰鞋包", "轻量缓震跑步鞋", "透气网面，回弹中底，日常通勤与跑步皆宜。", "https://picsum.photos/seed/shoes/640/480", 35900, 90},
		{"服饰鞋包", "通勤双肩背包", "大容量独立电脑仓，防泼水面料。", "https://picsum.photos/seed/backpack/640/480", 15900, 110},
		{"食品生鲜", "云南小粒咖啡豆 500g", "中度烘焙，坚果与焦糖风味。", "https://picsum.photos/seed/coffee/640/480", 6900, 200},
		{"食品生鲜", "有机纯牛奶 200ml×12", "有机牧场奶源，高钙高蛋白。", "https://picsum.photos/seed/milk/640/480", 5490, 150},
		{"食品生鲜", "每日坚果礼盒 30 包", "多种坚果科学配比，独立小包装。", "https://picsum.photos/seed/nuts/640/480", 12900, 80},
		{"运动户外", "瑜伽垫 加厚防滑", "TPE 环保材质，高回弹，附赠绑带。", "https://picsum.photos/seed/yoga/640/480", 9900, 100},
	}

	for _, sp := range list {
		var p product.Product
		err := db.Where("name = ?", sp.name).First(&p).Error
		if err == gorm.ErrRecordNotFound {
			p = product.Product{
				CategoryID:  catIDs[sp.category],
				Name:        sp.name,
				Description: sp.desc,
				PriceCents:  sp.price,
				Stock:       sp.stock,
				Status:      product.StatusOnSale,
				ImageURL:    sp.image,
			}
			if err := db.Create(&p).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

func seedCoupons(db *gorm.DB) error {
	now := time.Now()
	coupons := []coupon.Coupon{
		{
			Code: "WELCOME10", Name: "新人满50减10", Type: coupon.TypeFixed,
			Value: 1000, MinAmountCents: 5000, Total: 100, PerUserLimit: 1,
			StartAt: now.Add(-time.Hour), EndAt: now.AddDate(0, 1, 0), Status: coupon.StatusOn,
		},
		{
			Code: "SAVE20", Name: "满200减20", Type: coupon.TypeFixed,
			Value: 2000, MinAmountCents: 20000, Total: 100, PerUserLimit: 1,
			StartAt: now.Add(-time.Hour), EndAt: now.AddDate(0, 1, 0), Status: coupon.StatusOn,
		},
		{
			Code: "SAVE10P", Name: "9折优惠券", Type: coupon.TypePercent,
			Value: 90, MinAmountCents: 10000, Total: 50, PerUserLimit: 1,
			StartAt: now.Add(-time.Hour), EndAt: now.AddDate(0, 1, 0), Status: coupon.StatusOn,
		},
	}
	for i := range coupons {
		c := coupons[i]
		var existing coupon.Coupon
		if err := db.Where("code = ?", c.Code).First(&existing).Error; err == gorm.ErrRecordNotFound {
			if err := db.Create(&c).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}
