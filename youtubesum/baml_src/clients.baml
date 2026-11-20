client<llm> ZaiGLM {
  provider anthropic
  options {
    model "glm-5"
    base_url "https://api.z.ai/api/anthropic"
    api_key "fb9a8b63321d45ed9d3f7f81e2d86cfe.tK45SFsa5RWfbjPa"
    max_tokens 131072
  }
  retry_policy Exponential
}

client<llm> ZaiGLMOAI {
  provider anthropic
  options {
    model "glm-4.7"
    base_url  "https://api.z.ai/api/paas/v4/"
    api_key "fb9a8b63321d45ed9d3f7f81e2d86cfe.tK45SFsa5RWfbjPa"
  }
}

client<llm> ZaiGLMAir {
  provider anthropic
  options {
    model "glm-4.7-air"
    base_url "https://api.z.ai/api/anthropic"
    api_key "fb9a8b63321d45ed9d3f7f81e2d86cfe.tK45SFsa5RWfbjPa"
  }
}


client<llm> ZaiGLMV {
  provider openai-generic
  options {
    model "glm-4.5v"
    base_url "https://api.z.ai/api/paas/v4/"
    api_key "fb9a8b63321d45ed9d3f7f81e2d86cfe.tK45SFsa5RWfbjPa"
    headers {
      "X-Title" "4.5V MCP Local"
    }
  }
}

client<llm> ZaiGLMVFlash {
  provider openai-generic
  options {
    model "glm-4.6v-flash"
    base_url "https://api.z.ai/api/paas/v4/"
    api_key "fb9a8b63321d45ed9d3f7f81e2d86cfe.tK45SFsa5RWfbjPa"
    http {
      connect_timeout_ms 100000
      time_to_first_token_timeout_ms 100000
      request_timeout_ms 260000
    }
  }
}

retry_policy Exponential {
  max_retries 5
  strategy {
    type exponential_backoff
    delay_ms 3000
    multiplier 1.5
    max_delay_ms 60000
  }
}
