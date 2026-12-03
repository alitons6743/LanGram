package main

import (
	"net/http"
	"strings"
	"time"
)

type nftCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ImageURL    string `json:"image_url"`
	MetadataURI string `json:"metadata_uri"`
	Chain       string `json:"chain"`
}
type nftResponse struct {
	ID              string    `json:"id"`
	CreatorID       string    `json:"creator_id"`
	OwnerID         string    `json:"owner_id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	ImageURL        string    `json:"image_url"`
	MetadataURI     string    `json:"metadata_uri"`
	Chain           string    `json:"chain"`
	ContractAddress string    `json:"contract_address"`
	TokenID         string    `json:"token_id"`
	TxHash          string    `json:"tx_hash"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
}

func (a *App) listNFTs(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id::text,creator_id::text,owner_id::text,name,description,image_url,metadata_uri,chain,contract_address,token_id,tx_hash,status,created_at FROM nfts WHERE owner_id=$1 ORDER BY created_at DESC LIMIT 100`, uid)
	if err != nil {
		fail(w, 500, "server_error", "Could not load NFTs.")
		return
	}
	defer rows.Close()
	out := []nftResponse{}
	for rows.Next() {
		var n nftResponse
		if rows.Scan(&n.ID, &n.CreatorID, &n.OwnerID, &n.Name, &n.Description, &n.ImageURL, &n.MetadataURI, &n.Chain, &n.ContractAddress, &n.TokenID, &n.TxHash, &n.Status, &n.CreatedAt) == nil {
			out = append(out, n)
		}
	}
	jsonOut(w, 200, map[string]any{"items": out})
}

func (a *App) createNFT(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.authenticatedUser(r)
	if !ok {
		fail(w, 401, "unauthorized", "Bearer token required.")
		return
	}
	var req nftCreateRequest
	if !decode(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	req.ImageURL = strings.TrimSpace(req.ImageURL)
	req.MetadataURI = strings.TrimSpace(req.MetadataURI)
	req.Chain = strings.ToLower(strings.TrimSpace(req.Chain))
	if len(req.Name) < 1 || len(req.Name) > 100 || len(req.Description) > 1000 || req.ImageURL == "" || !(strings.HasPrefix(req.ImageURL, "https://") || strings.HasPrefix(req.ImageURL, "ipfs://")) {
		fail(w, 400, "invalid_input", "Name (1–100 chars) and HTTPS/IPFS image URL are required; description max 1000 chars.")
		return
	}
	if req.Chain == "" {
		req.Chain = "polygon"
	}
	allowed := map[string]bool{"polygon": true, "ethereum": true, "base": true, "arbitrum": true, "optimism": true, "solana": true, "testnet": true}
	if !allowed[req.Chain] {
		fail(w, 400, "unsupported_chain", "Supported labels: polygon, ethereum, base, arbitrum, optimism, solana, testnet.")
		return
	}
	var n nftResponse
	err := a.db.QueryRow(r.Context(), `INSERT INTO nfts(creator_id,owner_id,name,description,image_url,metadata_uri,chain,status) VALUES($1,$1,$2,$3,$4,$5,$6,'draft') RETURNING id::text,creator_id::text,owner_id::text,name,description,image_url,metadata_uri,chain,contract_address,token_id,tx_hash,status,created_at`, uid, req.Name, req.Description, req.ImageURL, req.MetadataURI, req.Chain).Scan(&n.ID, &n.CreatorID, &n.OwnerID, &n.Name, &n.Description, &n.ImageURL, &n.MetadataURI, &n.Chain, &n.ContractAddress, &n.TokenID, &n.TxHash, &n.Status, &n.CreatedAt)
	if err != nil {
		fail(w, 500, "server_error", "Could not create NFT draft.")
		return
	}
	jsonOut(w, 201, n)
}
