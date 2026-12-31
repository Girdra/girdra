package api

type idInput struct {
	ID string `path:"id"`
}

type versionInput struct {
	ID   string `path:"id"`
	Body struct {
		Version uint64 `json:"version" minimum:"1"`
	}
}
