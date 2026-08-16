# API 文档

所有接口返回 JSON。基础路径为 `http://localhost:8080`。

## 错误响应

统一格式：
```json
{"error": "错误信息"}
```

## 1. 登记滤光片

- 方法：`POST /filters`
- 请求体：
```json
{
  "name": "滤光片名称",
  "band": "V",
  "description": "描述"
}
```
- 成功响应：`201 Created`
```json
{
  "id": "F001",
  "name": "滤光片名称",
  "band": "V",
  "description": "描述",
  "created_at": "2025-01-01T12:00:00Z"
}
```

## 2. 记录校准结果

- 方法：`POST /filters/{filter_id}/calibrations`
- 请求体：
```json
{
  "result": "pass|fail",
  "valid_until": "2025-01-02T12:00:00Z"
}
```
- 成功响应：`201 Created`
```json
{
  "id": "C001",
  "filter_id": "F001",
  "result": "pass",
  "calibrated_at": "2025-01-01T12:00:00Z",
  "valid_until": "2025-01-02T12:00:00Z"
}
```

## 3. 创建预约

- 方法：`POST /reservations`
- 请求体：
```json
{
  "filter_id": "F001",
  "observer": "张三",
  "start_time": "2025-01-01T14:00:00Z",
  "end_time": "2025-01-01T16:00:00Z"
}
```
- 成功响应：`201 Created`
```json
{
  "id": "R001",
  "filter_id": "F001",
  "observer": "张三",
  "start_time": "2025-01-01T14:00:00Z",
  "end_time": "2025-01-01T16:00:00Z",
  "status": "active",
  "created_at": "2025-01-01T12:00:00Z"
}
```

## 4. 取消预约

- 方法：`DELETE /reservations/{reservation_id}`
- 成功响应：`200 OK`，返回取消后的预约对象（状态为 `cancelled`）。

## 5. 领用滤光片

- 方法：`POST /borrows`
- 请求体：
```json
{
  "filter_id": "F001",
  "observer": "李四"
}
```
- 成功响应：`201 Created`
```json
{
  "id": "B001",
  "filter_id": "F001",
  "observer": "李四",
  "borrowed_at": "2025-01-01T12:00:00Z"
}
```

## 6. 归还滤光片

- 方法：`POST /returns/{borrow_id}`
- 成功响应：`200 OK`
```json
{
  "id": "B001",
  "filter_id": "F001",
  "observer": "李四",
  "borrowed_at": "2025-01-01T12:00:00Z",
  "returned_at": "2025-01-01T13:00:00Z"
}
```

## 7. 查询可用滤光片

- 方法：`GET /filters/available?band=V`
- 查询参数：`band` 可选，指定波段。
- 成功响应：`200 OK`
```json
[
  {
    "id": "F001",
    "name": "滤光片名称",
    "band": "V",
    "description": "描述",
    "created_at": "2025-01-01T12:00:00Z"
  }
]
```
