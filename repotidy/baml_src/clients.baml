client<llm> Cerebras {
  provider openai-generic
  options {
    model "zai-glm-4.6"
    base_url "https://api.cerebras.ai/v1"
    api_key env.CEREBRAS_API_KEY
  }
}
