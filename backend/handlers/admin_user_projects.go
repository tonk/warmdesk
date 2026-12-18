package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"gorm.io/gorm"
)

// AdminGetUserProjects returns the project IDs the user is currently a member of.
func AdminGetUserProjects(c *gin.Context) {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	var members []models.ProjectMember
	database.DB.Where("user_id = ?", userID).Find(&members)

	ids := make([]uint, len(members))
	for i, m := range members {
		ids[i] = m.ProjectID
	}
	c.JSON(http.StatusOK, gin.H{"project_ids": ids})
}

// AdminSetUserProjects syncs a user's project memberships to exactly the given list.
// Existing memberships not in the list are removed; missing ones are added as "member".
// A membership where the user is the project's only owner is kept, so no
// project is left without an owner; those project IDs come back in
// kept_sole_owner. project_ids is the resulting membership list.
func AdminSetUserProjects(c *gin.Context) {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	var req struct {
		ProjectIDs []uint `json:"project_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	desired := make(map[uint]bool, len(req.ProjectIDs))
	for _, id := range req.ProjectIDs {
		desired[id] = true
	}

	kept := []uint{}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var current []models.ProjectMember
		if err := tx.Where("user_id = ?", userID).Find(&current).Error; err != nil {
			return err
		}
		currentSet := make(map[uint]bool, len(current))
		for _, m := range current {
			currentSet[m.ProjectID] = true
		}

		for _, m := range current {
			if desired[m.ProjectID] {
				continue
			}
			if m.Role == "owner" {
				var owners int64
				if err := tx.Model(&models.ProjectMember{}).
					Where("project_id = ? AND role = ?", m.ProjectID, "owner").
					Count(&owners).Error; err != nil {
					return err
				}
				if owners <= 1 {
					kept = append(kept, m.ProjectID)
					continue
				}
			}
			if err := tx.Where("project_id = ? AND user_id = ?", m.ProjectID, userID).
				Delete(&models.ProjectMember{}).Error; err != nil {
				return err
			}
		}

		for _, pid := range req.ProjectIDs {
			if currentSet[pid] {
				continue
			}
			if err := tx.Create(&models.ProjectMember{ProjectID: pid, UserID: uint(userID), Role: "member"}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update project memberships"})
		return
	}

	var members []models.ProjectMember
	database.DB.Where("user_id = ?", userID).Find(&members)
	ids := make([]uint, len(members))
	for i, m := range members {
		ids[i] = m.ProjectID
	}
	c.JSON(http.StatusOK, gin.H{"project_ids": ids, "kept_sole_owner": kept})
}
