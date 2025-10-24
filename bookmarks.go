package main

type Bookmarks []struct {
	Title string `json:"title"`
	Page  int    `json:"page"`
	Kids  []struct {
		Title string `json:"title"`
		Page  int    `json:"page"`
	} `json:"kids,omitempty"`
}

type Bookmark struct {
	Title string     `json:"title"`
	Page  int        `json:"page"`
	Kids  []Bookmark `json:"kids,omitempty"`
}
