package seed

import (
	"embed"
	"encoding/json"

	"followup/internal/models"
)

//go:embed seed.json
var fs embed.FS

// Load 读取内嵌的 mock 数据。
func Load() (models.StoreData, error) {
	raw, err := fs.ReadFile("seed.json")
	if err != nil {
		return models.StoreData{}, err
	}
	var data models.StoreData
	err = json.Unmarshal(raw, &data)
	return data, err
}

// MustLoad 启动期使用，失败直接 panic。
func MustLoad() models.StoreData {
	data, err := Load()
	if err != nil {
		panic(err)
	}
	return data
}
