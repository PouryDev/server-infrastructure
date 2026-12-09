<?php
// Read-only production snapshot; stdout contains secrets and customer data.
// Invoke with PHP in the existing Laravel root and stream directly to a private local file.
declare(strict_types=1);
try {
    require getcwd().'/vendor/autoload.php';
    Dotenv\Dotenv::createImmutable(getcwd())->safeLoad();
    $cached=is_file(getcwd().'/bootstrap/cache/config.php') ? require getcwd().'/bootstrap/cache/config.php' : [];
    $env=static fn(string $name,$default='')=>$_ENV[$name]??$_SERVER[$name]??$default;
    $kind=$cached['database']['default']??$env('DB_CONNECTION','mysql');
    if(!in_array($kind,['mysql','mariadb'],true)){throw new RuntimeException('unsupported database driver');}
    $c=$cached['database']['connections'][$kind]??[];
    $dsn='mysql:host='.($c['host']??$env('DB_HOST','127.0.0.1')).';port='.($c['port']??$env('DB_PORT','3306')).';dbname='.($c['database']??$env('DB_DATABASE')).';charset=utf8mb4';
    $socket=$c['unix_socket']??$env('DB_SOCKET');
    if($socket!=='')$dsn='mysql:unix_socket='.$socket.';dbname='.($c['database']??$env('DB_DATABASE')).';charset=utf8mb4';
    $db=new PDO($dsn,$c['username']??$env('DB_USERNAME'),$c['password']??$env('DB_PASSWORD'),[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_EMULATE_PREPARES=>false]);
    $db->exec('SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ');
    $db->exec('START TRANSACTION WITH CONSISTENT SNAPSHOT, READ ONLY');
    $result=['exported_at'=>gmdate('c'),'metadata'=>$db->query('SELECT VERSION() AS version, @@character_set_database AS charset, @@collation_database AS collation, @@session.time_zone AS database_timezone, @@sql_mode AS sql_mode')->fetch(PDO::FETCH_ASSOC),'privateConfig'=>[],'schema'=>[],'tables'=>[]];
    $result['metadata']['application_timezone']=$cached['app']['timezone']??'UTC';
    foreach(['APP_KEY','APP_CIPHER','ZIBAL_MERCHANT_ID','ZIBAL_SANDBOX','ZARINPAL_MERCHANT_ID','ZARINPAL_SANDBOX']as $key)$result['privateConfig'][$key]=$env($key);
    $result['privateConfig']['APP_KEY']=$cached['app']['key']??$result['privateConfig']['APP_KEY'];
    $result['privateConfig']['APP_CIPHER']=$cached['app']['cipher']??($result['privateConfig']['APP_CIPHER']?:'AES-256-CBC');
    $sql="SET NAMES utf8mb4;\nSET FOREIGN_KEY_CHECKS=0;\n";
    $quote=static fn($value)=>$value===null?'NULL':(is_int($value)||is_float($value)?(string)$value:"UNHEX('".bin2hex((string)$value)."')");
    foreach($db->query("SELECT TABLE_NAME,ENGINE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_TYPE='BASE TABLE' ORDER BY TABLE_NAME")->fetchAll(PDO::FETCH_ASSOC)as $entry){
        $name=$entry['TABLE_NAME'];$identifier='`'.str_replace('`','``',$name).'`';
        $ddl=$db->query('SHOW CREATE TABLE '.$identifier)->fetch(PDO::FETCH_NUM)[1];
        $rows=$db->query('SELECT * FROM '.$identifier)->fetchAll(PDO::FETCH_ASSOC);
        $result['schema'][$name]=['engine'=>$entry['ENGINE'],'create'=>$ddl,'rows'=>count($rows)];
        $result['tables'][$name]=$rows;
        $sql.='DROP TABLE IF EXISTS '.$identifier.";\n".$ddl.";\n";
        foreach($rows as $row){$columns=array_map(static fn($key)=>'`'.str_replace('`','``',$key).'`',array_keys($row));$sql.='INSERT INTO '.$identifier.' ('.implode(',',$columns).') VALUES ('.implode(',',array_map($quote,array_values($row))).");\n";}
    }
    $db->rollBack();
    $sql.="SET FOREIGN_KEY_CHECKS=1;\n";
    $result['sql_dump_base64']=base64_encode($sql);
    $json=json_encode($result,JSON_THROW_ON_ERROR|JSON_INVALID_UTF8_SUBSTITUTE|JSON_UNESCAPED_UNICODE|JSON_UNESCAPED_SLASHES);
    // Docker/SSH pipes can accept a short write; never silently truncate the archive.
    $written=0;
    while($written<strlen($json)){
        $bytes=fwrite(STDOUT,substr($json,$written,65536));
        if($bytes===false||$bytes===0)throw new RuntimeException('snapshot output interrupted');
        $written+=$bytes;
    }
} catch(Throwable $error) {
    // Do not leak DSNs, credentials, SQL values, or customer rows to terminal logs.
    fwrite(STDERR,"Read-only snapshot failed (".get_class($error).").\n");
    exit(1);
}
