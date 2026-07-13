package game

var Recipes = []Recipe{
	{ID: "berry_tart", Label: "Sunberry Tart", Kind: "cook", Ingredients: map[string]int{"berry": 3, "wheat": 1}, Output: "berry_tart", Count: 1, XP: 18},
	{ID: "river_stew", Label: "River Stew", Kind: "cook", Ingredients: map[string]int{"fish": 2, "carrot": 1}, Output: "river_stew", Count: 1, XP: 24},
	{ID: "garden_salad", Label: "Garden Salad", Kind: "cook", Ingredients: map[string]int{"carrot": 2, "flower": 1}, Output: "garden_salad", Count: 1, XP: 16},
	{ID: "sunbread", Label: "Honey Sunbread", Kind: "cook", Ingredients: map[string]int{"wheat": 3, "berry": 1}, Output: "sunbread", Count: 2, XP: 20},
	{ID: "pumpkin_soup", Label: "Velvet Pumpkin Soup", Kind: "cook", Ingredients: map[string]int{"pumpkin": 2, "flower": 1}, Output: "pumpkin_soup", Count: 1, XP: 26},
	{ID: "picnic_basket", Label: "Picnic Basket", Kind: "craft", Ingredients: map[string]int{"wood": 3, "flower": 2}, Output: "picnic_basket", Count: 1, XP: 22},
	{ID: "garden_sign", Label: "Garden Sign", Kind: "craft", Ingredients: map[string]int{"wood": 2, "flower": 1}, Output: "sign", Count: 1, XP: 18},
	{ID: "planter_box", Label: "Planter Box", Kind: "craft", Ingredients: map[string]int{"wood": 3, "stone": 1}, Output: "planter", Count: 1, XP: 24},
}

var Catalog = []CatalogEntry{
	{ID: "seed_wheat", Label: "Wheat Seeds", Kind: "seed", Price: 4, Sell: 1, Asset: "Crop_Seed", MinLevel: 1},
	{ID: "seed_carrot", Label: "Carrot Seeds", Kind: "seed", Price: 6, Sell: 1, Asset: "Crop_Seed", MinLevel: 1},
	{ID: "seed_pumpkin", Label: "Pumpkin Seeds", Kind: "seed", Price: 9, Sell: 2, Asset: "Crop_Seed", MinLevel: 2},
	{ID: "chair", Label: "Mint Chair", Kind: "furniture", Price: 35, Sell: 18, Asset: "Chair", MinLevel: 1},
	{ID: "table", Label: "Round Table", Kind: "furniture", Price: 50, Sell: 25, Asset: "Table", MinLevel: 2},
	{ID: "lamp", Label: "Glow Lamp", Kind: "furniture", Price: 70, Sell: 35, Asset: "Lamp", MinLevel: 3},
	{ID: "bench", Label: "Garden Bench", Kind: "furniture", Price: 45, Sell: 22, Asset: "Bench", MinLevel: 2},
	{ID: "crate", Label: "Keepsake Crate", Kind: "furniture", Price: 30, Sell: 15, Asset: "Crate", MinLevel: 1},
	{ID: "sign", Label: "Garden Sign", Kind: "furniture", Price: 28, Sell: 14, Asset: "Sign", MinLevel: 1},
	{ID: "planter", Label: "Planter Box", Kind: "furniture", Price: 38, Sell: 19, Asset: "Plot", MinLevel: 2},
}

var DailyQuests = []Quest{
	{ID: "gatherer", Label: "Gather 3 wild treasures", Kind: "gather", Goal: 3, Reward: 40},
	{ID: "green_thumb", Label: "Tend 3 garden plots", Kind: "farm", Goal: 3, Reward: 45},
	{ID: "neighbor", Label: "Send a town message", Kind: "social", Goal: 1, Reward: 25},
}

func findRecipe(id string) (Recipe, bool) {
	for _, recipe := range Recipes {
		if recipe.ID == id {
			return recipe, true
		}
	}
	return Recipe{}, false
}

func findCatalog(id string) (CatalogEntry, bool) {
	for _, entry := range Catalog {
		if entry.ID == id {
			return entry, true
		}
	}
	return CatalogEntry{}, false
}
