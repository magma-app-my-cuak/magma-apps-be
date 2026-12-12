package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/session"
)

func (c *identityController) loginMobile(ctx fiber.Ctx) error {
	var req dto.MobileLoginRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	res, err := c.identityService.LoginMobile(ctx.Context(), req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func (c *identityController) getProfile(ctx fiber.Ctx) error {
	res, err := c.identityService.GetProfile(ctx.Context(), middlewares.MobileUserID(ctx))
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func (c *identityController) updateProfile(ctx fiber.Ctx) error {
	var req dto.UpdateProfileRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	res, err := c.identityService.UpdateProfile(ctx.Context(), middlewares.MobileUserID(ctx), req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func (c *identityController) registerDevice(ctx fiber.Ctx) error {
	var req dto.RegisterDeviceRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	res, err := c.identityService.RegisterDevice(ctx.Context(), middlewares.MobileUserID(ctx), req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}

func (c *identityController) loginOperator(ctx fiber.Ctx) error {
	var req dto.OperatorLoginRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	token, expiresAt, err := c.identityService.LoginOperator(ctx.Context(), req)
	if err != nil {
		return err
	}
	session.SetOperatorCookie(ctx, token, expiresAt, c.secureCookie)
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"expires_at": expiresAt})
}

func (c *identityController) getOperator(ctx fiber.Ctx) error {
	return response.SendResponse(ctx, http.StatusOK, middlewares.Operator(ctx))
}

func (c *identityController) listOperatorRegions(ctx fiber.Ctx) error {
	operator := middlewares.Operator(ctx)
	regions, err := c.identityService.ListOperatorRegions(ctx.Context(), operator.ID, ctx.Query("region_id"))
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"regions": regions})
}

func (c *identityController) logoutOperator(ctx fiber.Ctx) error {
	if token := session.OperatorToken(ctx); token != "" {
		if err := c.identityService.LogoutOperator(ctx.Context(), token); err != nil {
			return err
		}
	}
	session.ClearOperatorCookie(ctx, c.secureCookie)
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"status": "logged_out"})
}
