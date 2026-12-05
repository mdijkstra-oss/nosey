organization_id = "48cc48c7-4a2f-4a71-8bbe-b6069252dff4"

# The short life is deliberate: CI cannot deploy after this date.
api_key_expires_at = "2026-12-18T00:00:00Z"

webfuse_space_id     = "4933"
webfuse_extension_id = "2753"

backend_image_tag = "b556081"
gateway_image_tag = "c1df269"

# The words of the default list, plus the cart, login and account paths of amazon.com.
backend_sensitive_paths = "/checkout,/billing,/settings,/cart,/buy,/signin,/login,/register,/your-account,/order-history,/addresses,/yourpayments,/wallet"
