package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/api/handler"
)

func TestJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	handler.JSON(rec, http.StatusOK, map[string]string{"key": "value"})

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var resp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)

	data := resp.Data.(map[string]interface{})
	assert.Equal(t, "value", data["key"])
	assert.Nil(t, resp.Meta)
}

func TestJSON_NilData(t *testing.T) {
	rec := httptest.NewRecorder()
	handler.JSON(rec, http.StatusNoContent, nil)

	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestJSONPaginated(t *testing.T) {
	rec := httptest.NewRecorder()
	data := []map[string]string{{"name": "a"}, {"name": "b"}}
	handler.JSONPaginated(rec, http.StatusOK, data, 10, 2, 0)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp handler.Response
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)

	assert.NotNil(t, resp.Meta)
	assert.Equal(t, 10, resp.Meta.Total)
	assert.Equal(t, 2, resp.Meta.Limit)
	assert.Equal(t, 0, resp.Meta.Offset)
}

func TestJSONError(t *testing.T) {
	rec := httptest.NewRecorder()
	handler.JSONError(rec, http.StatusBadRequest, "something went wrong")

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var resp handler.ErrorResponse
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)

	assert.Equal(t, http.StatusBadRequest, resp.Error.Code)
	assert.Equal(t, "something went wrong", resp.Error.Message)
}
