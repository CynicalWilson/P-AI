# p-ai (Python SDK)

Standard library only. See the repository's `docs/` folder for the full guide:
`docs/quickstart-python.md` and `docs/reference-python.md`.

```python
import pai

ai = pai.connect(app_id="my-app", bundle_dir="path/to/pai")
print(ai.chat("Say hello in five words."))
```
