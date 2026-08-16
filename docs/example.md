# 使用示例

以下示例使用 `curl` 命令展示完整操作流程。假设服务运行在 `localhost:8080`。

## 1. 登记滤光片

```bash
curl -X POST http://localhost:8080/filters \
  -H "Content-Type: application/json" \
  -d '{"name":"Johnson V 滤光片","band":"V","description":"标准 V 波段"}'
```

响应：
```json
{"id":"F001","name":"Johnson V 滤光片","band":"V","description":"标准 V 波段","created_at":"2025-01-01T12:00:00Z"}
```

## 2. 记录校准

```bash
curl -X POST http://localhost:8080/filters/F001/calibrations \
  -H "Content-Type: application/json" \
  -d '{"result":"pass","valid_until":"2025-02-01T00:00:00Z"}'
```

## 3. 创建预约

```bash
curl -X POST http://localhost:8080/reservations \
  -H "Content-Type: application/json" \
  -d '{"filter_id":"F001","observer":"王五","start_time":"2025-01-02T10:00:00Z","end_time":"2025-01-02T12:00:00Z"}'
```

## 4. 查询可用滤光片（V 波段）

```bash
curl "http://localhost:8080/filters/available?band=V"
```

## 5. 领用滤光片

注意：当前时刻落在预约时间段内时，只有该预约的观测者可以领用；当前没有预约占用时可以直接领用。

```bash
curl -X POST http://localhost:8080/borrows \
  -H "Content-Type: application/json" \
  -d '{"filter_id":"F001","observer":"李四"}'
```

## 6. 归还滤光片

```bash
curl -X POST http://localhost:8080/returns/B001
```

## 7. 取消预约

```bash
curl -X DELETE http://localhost:8080/reservations/R001
```

取消后，该时间段立即释放，其他用户可以重新预约或领用。
